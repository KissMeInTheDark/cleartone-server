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

/** 启动时索引只读目录，内容相同的文件共用一个标识。 */
@Service
class Library(env: Environment) {
    private val assets: Map<String, Asset>
    val tracks: List<Track>

    init {
        val root = Path.of(env.getProperty("CT_MEDIA", "media"))
        require(Files.isDirectory(root)) { "媒体目录不存在，请先运行初始化工具" }
        assets = Files.newDirectoryStream(root, "*.ct").use { paths ->
            paths.sorted().mapNotNull { path ->
                val attrs = Files.readAttributes(path, BasicFileAttributes::class.java, LinkOption.NOFOLLOW_LINKS)
                if (!attrs.isRegularFile) return@mapNotNull null
                require(attrs.size() in 120..Int.MAX_VALUE.toLong() && attrs.size() % 120 == 0L) {
                    "媒体包长度不合法，请使用 prepare.py 重新导入"
                }
                val hash = MessageDigest.getInstance("SHA-256")
                DigestInputStream(Files.newInputStream(path), hash).use { it.transferTo(OutputStream.nullOutputStream()) }
                val id = HexFormat.of().formatHex(hash.digest())
                Asset(path, attrs, Track(id, path.fileName.toString().removeSuffix(".ct"), attrs.size() / 120 * 20))
            }.associateBy { it.track.id }
        }
        tracks = assets.values.map { it.track }
    }

    /** 仅接收整帧起点的开放区间，拒绝无版本续传，避免位置漂移或混入另一曲目。 */
    fun send(id: String, range: String?, version: String?, response: HttpServletResponse) {
        val asset = assets[id] ?: run { response.status = 404; return }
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
