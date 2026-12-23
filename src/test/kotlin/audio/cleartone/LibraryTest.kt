package audio.cleartone

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import org.springframework.mock.env.MockEnvironment
import org.springframework.mock.web.MockHttpServletResponse
import java.nio.file.Files
import java.nio.file.Path
import java.nio.file.StandardCopyOption
import java.security.MessageDigest
import java.util.HexFormat

/** 验证容器数据卷的实时索引更新与异常隔离。 */
class LibraryTest {
    /** 模拟扫描器原子替换，禁止部分写入、错误路径或丢失的输入破坏正在播放的库。 */
    @Test
    fun indexLifecycle(@TempDir data: Path) {
        val root = Files.createDirectory(data.resolve("tracks"))
        val manifest = data.resolve("library.tsv")
        val library = Library(MockEnvironment().withProperty("CT_MEDIA", root.toString())
            .withProperty("CT_INDEX", manifest.toString()))
        assertEquals(emptyList<Track>(), library.tracks)
        val payload = ByteArray(360) { it.toByte() }
        val id = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(payload))
        Files.write(root.resolve("$id.ct"), payload)
        Files.writeString(manifest, "$id\t故事集/第一章\n")
        val expected = listOf(Track(id, "故事集/第一章", 60))
        assertEquals(expected, library.tracks)
        Files.writeString(manifest, "../invalid\t无效\n")
        assertEquals(expected, library.tracks)
        val response = MockHttpServletResponse()
        library.send(id, "bytes=120-", "\"$id\"", response)
        assertEquals(206, response.status)
        assertEquals(240, response.contentAsByteArray.size)
        val next = Files.writeString(data.resolve("next"), "")
        Files.move(next, manifest, StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING)
        assertEquals(emptyList<Track>(), library.tracks)
    }
}
