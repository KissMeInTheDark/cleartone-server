package audio.cleartone

import io.swagger.v3.oas.annotations.Operation
import io.swagger.v3.oas.annotations.Parameter
import io.swagger.v3.oas.annotations.tags.Tag
import jakarta.servlet.http.HttpServletResponse
import org.springframework.core.env.Environment
import org.springframework.stereotype.Service
import org.springframework.web.bind.annotation.GetMapping
import org.springframework.web.bind.annotation.PathVariable
import org.springframework.web.bind.annotation.RequestHeader
import org.springframework.web.bind.annotation.RestController
import java.io.OutputStream
import java.nio.file.Files
import java.nio.file.LinkOption
import java.nio.file.Path
import java.nio.file.attribute.BasicFileAttributes
import java.security.DigestInputStream
import java.security.MessageDigest
import java.util.HexFormat

/** 公开给管理员的媒体元数据，不暴露文件系统。 */
data class Track(val id: String, val title: String, val durationMs: Long)

/** 固定帧文件的启动快照，版本号由全部内容计算。 */
private class Asset(val path: Path, val attrs: BasicFileAttributes, val track: Track)

/** 只读索引的快照。扫描器通过原子替换发布，读者只能看到完整版本。 */
private class Catalog(val stamp: BasicFileAttributes?, val assets: Map<String, Asset>) {
    val tracks = assets.values.map { it.track }
}

/** 已转码文件目录与原始媒体源分离。没有配置清单时支持单独运行 JAR 读取定长包。 */
@Service
class Library(env: Environment) {
    private val root = Path.of(env.getProperty("CT_MEDIA", "media"))
    private val index = env.getProperty("CT_INDEX")?.let { Path.of(it) }
    private val logger = org.slf4j.LoggerFactory.getLogger(Library::class.java)
    private val idPattern = Regex("[a-f0-9]{64}")
    private var catalog: Catalog

    /** 由管理请求检查索引是否更新，不在播放线程里做音频探测和转码。 */
    val tracks: List<Track>
        get() = current().tracks

    init {
        require(Files.isDirectory(root)) { "媒体目录不存在，请先创建或挂载数据卷" }
        catalog = Catalog(null, if (index == null) standalone() else emptyMap())
    }

    /** 仅接收常规文件，时长从每包 120 字节、20 ms 推算。 */
    private fun asset(path: Path, id: String, title: String): Asset {
        val attrs = Files.readAttributes(path, BasicFileAttributes::class.java, LinkOption.NOFOLLOW_LINKS)
        require(attrs.isRegularFile && attrs.size() in 120..Int.MAX_VALUE.toLong() && attrs.size() % 120 == 0L) {
            "媒体包长度不合法，请重新导入"
        }
        return Asset(path, attrs, Track(id, title, attrs.size() / 120 * 20))
    }

    /** 兼容单独的已转码目录，不要求独立 JAR 所在主机安装 FFmpeg。 */
    private fun standalone(): Map<String, Asset> = Files.newDirectoryStream(root, "*.ct").use { paths ->
        paths.sorted().filter { Files.isRegularFile(it, LinkOption.NOFOLLOW_LINKS) }.map { path ->
            val hash = MessageDigest.getInstance("SHA-256")
            DigestInputStream(Files.newInputStream(path, LinkOption.NOFOLLOW_LINKS), hash).use {
                it.transferTo(OutputStream.nullOutputStream())
            }
            asset(path, HexFormat.of().formatHex(hash.digest()), path.fileName.toString().removeSuffix(".ct"))
        }.associateBy { it.track.id }
    }

    /** 只允许不可变的内容地址，标题绝不参与路径拼接。每次仅在索引实际变化时重载。 */
    @Synchronized
    private fun current(): Catalog {
        val manifest = index ?: return catalog
        try {
            val stamp = Files.readAttributes(manifest, BasicFileAttributes::class.java, LinkOption.NOFOLLOW_LINKS)
            require(stamp.isRegularFile)
            val old = catalog.stamp
            if (old != null && old.fileKey() == stamp.fileKey() &&
                old.lastModifiedTime() == stamp.lastModifiedTime() && old.size() == stamp.size()) return catalog
            val next = linkedMapOf<String, Asset>()
            Files.newInputStream(manifest, LinkOption.NOFOLLOW_LINKS).bufferedReader().useLines { lines ->
                lines.forEach { line ->
                    val fields = line.split('\t')
                    require(fields.size == 2 && idPattern.matches(fields[0]) && fields[1].isNotBlank())
                    val id = fields[0]
                    next[id] = asset(root.resolve("$id.ct"), id, fields[1])
                }
            }
            catalog = Catalog(stamp, next)
            logger.info("媒体索引已更新，曲目数={}", next.size)
        } catch (_: java.nio.file.NoSuchFileException) {
            // 首次后台扫描未完成时允许空曲库，异常丢失时保留上次可用快照。
            if (catalog.stamp != null) logger.warn("媒体索引或文件缺失，保留上次快照")
        } catch (_: java.io.IOException) {
            logger.warn("无法读取媒体索引，保留上次快照")
        } catch (_: IllegalArgumentException) {
            logger.warn("媒体索引格式错误，保留上次快照")
        }
        return catalog
    }

    /** 仅接收整帧起点的开放区间，拒绝无版本续传，避免位置漂移或混入另一曲目。 */
    fun send(id: String, range: String?, version: String?, response: HttpServletResponse) {
        val asset = current().assets[id] ?: run { response.status = 404; return }
        val size = asset.attrs.size()
        val tag = "\"$id\""
        val from = if (range == null) 0L else {
            val start = Regex("bytes=([0-9]+)-").matchEntire(range)?.groupValues?.get(1)?.toLongOrNull()
            if (start == null || start >= size || start % 120 != 0L) {
                response.setHeader("Content-Range", "bytes */$size")
                response.status = 416
                return
            }
            if (version != tag) {
                response.status = 412
                return
            }
            start
        }
        val now = runCatching {
            Files.readAttributes(asset.path, BasicFileAttributes::class.java, LinkOption.NOFOLLOW_LINKS)
        }.getOrNull()
        if (now == null || !now.isRegularFile || now.size() != size ||
            now.fileKey() != asset.attrs.fileKey() || now.lastModifiedTime() != asset.attrs.lastModifiedTime()) {
            response.status = 409
            return
        }
        Files.newInputStream(asset.path, LinkOption.NOFOLLOW_LINKS).buffered().use { input ->
            input.skipNBytes(from)
            response.contentType = "application/octet-stream"
            response.setHeader("ETag", tag)
            response.setHeader("Accept-Ranges", "bytes")
            if (range != null) {
                response.status = 206
                response.setHeader("Content-Range", "bytes $from-${size - 1}/$size")
            }
            response.setContentLengthLong(size - from)
            input.transferTo(response.outputStream)
        }
    }
}

/** 无状态媒体读取与存活探针。 */
@RestController
@Tag(name = "音频数据")
class MediaController(private val library: Library) {
    /** 返回进程就绪状态，空媒体目录也可登录管理。 */
    @GetMapping("/health")
    @Operation(summary = "检查进程是否就绪")
    fun health(): String = "ok"

    /** 输出无容器的 Opus 包，不将文件路径交给客户端。 */
    @GetMapping("/api/media/{id}")
    @Operation(summary = "获取整首音频或续传")
    fun stream(
        @Parameter(description = "媒体内容 SHA-256") @PathVariable id: String,
        @Parameter(description = "按 120 字节对齐的 bytes=N-") @RequestHeader("Range") range: String?,
        @Parameter(description = "续传时必须提供原始 ETag") @RequestHeader("If-Range") version: String?,
        response: HttpServletResponse
    ) = library.send(id, range, version, response)
}
