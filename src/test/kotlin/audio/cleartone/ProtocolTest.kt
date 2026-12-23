package audio.cleartone

import org.junit.jupiter.api.AfterAll
import org.junit.jupiter.api.Assertions.*
import org.junit.jupiter.api.BeforeAll
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.TestInstance
import org.junit.jupiter.api.io.TempDir
import org.springframework.boot.builder.SpringApplicationBuilder
import org.springframework.boot.web.server.context.WebServerApplicationContext
import org.springframework.context.ConfigurableApplicationContext
import tools.jackson.databind.ObjectMapper
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.nio.file.Files
import java.nio.file.Path
import java.security.MessageDigest
import java.util.HexFormat
import java.util.UUID

/** 在临时回环端口运行真实 HTTP 服务，以普通字节验证命令与断点，不解码或播放。 */
@TestInstance(TestInstance.Lifecycle.PER_CLASS)
class ProtocolTest {
    private lateinit var app: ConfigurableApplicationContext
    private lateinit var base: String
    private val client = HttpClient.newHttpClient()
    private val admin = UUID.randomUUID().toString()
    private val device = UUID.randomUUID().toString()
    private val bytes = ByteArray(480) { it.toByte() }
    private val id = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(bytes))

    private val large = ByteArray(3_072_000) { (it * 31 + it / 120).toByte() }
    private val largeId = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(large))

    /** 使用命令行覆盖外部配置，隔离开发者的密钥及曲库。 */
    @BeforeAll
    fun start(@TempDir root: Path) {
        Files.write(root.resolve("检查.ct"), bytes)
        Files.write(root.resolve("断线.ct"), large)
        app = SpringApplicationBuilder(Application::class.java).run(
            "--server.port=0", "--server.address=127.0.0.1", "--CT_MEDIA=$root",
            "--CT_ADMIN_KEY=$admin", "--CT_DEVICE_KEY=$device"
        )
        base = "http://127.0.0.1:${checkNotNull((app as WebServerApplicationContext).webServer).port}"
    }

    /** 释放所有监听端口与临时连接。 */
    @AfterAll
    fun close() {
        client.close()
        if (::app.isInitialized) app.close()
    }

    /** 通过 JDK 客户端发送和设备相同的表单与请求头。 */
    private fun call(path: String, key: String = "", body: String? = null,
                     range: String? = null, tag: String? = null): HttpResponse<ByteArray> {
        val req = HttpRequest.newBuilder(URI.create(base + path))
        if (key.isNotEmpty()) req.header("Authorization", "Bearer $key")
        if (range != null) req.header("Range", range)
        if (tag != null) req.header("If-Range", tag)
        if (body != null) req.header("Content-Type", "application/x-www-form-urlencoded")
            .POST(HttpRequest.BodyPublishers.ofString(body))
        return client.send(req.build(), HttpResponse.BodyHandlers.ofByteArray())
    }

    /** 验证两个身份不能互换，不接受缺少认证的操作。 */
    @Test
    fun access() {
        assertEquals(200, call("/health").statusCode())
        assertEquals(401, call("/api/state").statusCode())
        assertEquals(401, call("/api/media/$id", admin).statusCode())
        assertEquals(401, call("/api/control", device, "action=stop").statusCode())
        assertEquals(401, call("/api/sync", admin, "").statusCode())
        assertEquals(404, call("/.env").statusCode())
    }

    /** 模拟在包内断线，仅保留完整包，再按上一次的实体标识补齐。 */
    @Test
    fun resume() {
        val path = "/api/media/$id"
        val first = call(path, device)
        val tag = first.headers().firstValue("ETag").orElseThrow()
        assertEquals("\"$id\"", tag)
        assertEquals(200, first.statusCode())
        assertArrayEquals(bytes, first.body())
        val tail = call(path, device, range = "bytes=120-", tag = tag)
        assertEquals(206, tail.statusCode())
        assertEquals("bytes 120-479/480", tail.headers().firstValue("Content-Range").orElseThrow())
        assertArrayEquals(bytes, first.body().copyOf(120) + tail.body())
        assertEquals(412, call(path, device, range = "bytes=120-", tag = "other").statusCode())
        for (bad in listOf("bytes=1-", "bytes=480-", "bytes=-5", "bytes=0-3,5-")) {
            assertEquals(416, call(path, device, range = bad, tag = tag).statusCode())
        }
    }

    /** 连续 30 次在包中间关闭响应，验证服务端重复接受真实续传并且无重播、缺口。 */
    @Test
    fun repeatedMidPacketDisconnects() {
        val path = "/api/media/$largeId"
        val tag = "\"$largeId\""
        val collected = java.io.ByteArrayOutputStream(large.size)
        repeat(30) { round ->
            val start = collected.size()
            val req = HttpRequest.newBuilder(URI.create(base + path)).header("Authorization", "Bearer $device")
            if (start > 0) req.header("Range", "bytes=$start-").header("If-Range", tag)
            val stream = client.send(req.build(), HttpResponse.BodyHandlers.ofInputStream())
            stream.body().use { input ->
                assertEquals(if (start == 0) 200 else 206, stream.statusCode())
                assertEquals(tag, stream.headers().firstValue("ETag").orElseThrow())
                assertEquals((large.size - start).toLong(), stream.headers().firstValueAsLong("Content-Length").orElseThrow())
                if (start > 0) {
                    assertEquals("bytes $start-${large.lastIndex}/${large.size}",
                        stream.headers().firstValue("Content-Range").orElseThrow())
                }
                val length = 120 * (30 + round) + 1 + 3 * round
                val prefix = input.readNBytes(length)
                assertEquals(length, prefix.size)
                // 和设备一致，半包不进入续传游标，关闭连接后由下次请求重新获取。
                collected.write(prefix, 0, prefix.size / 120 * 120)
            }
        }
        val tail = call(path, device, range = "bytes=${collected.size()}-", tag = tag)
        assertEquals(206, tail.statusCode())
        collected.write(tail.body())
        assertArrayEquals(large, collected.toByteArray())
    }

    /** 控制与设备的迟到报告交错时，停止仍然优先，暂停不改曲目标识。 */
    @Test
    fun commands() {
        val mapper = ObjectMapper()
        val report = "generation=0&state=idle&error=none&bufferedMs=0&playedMs=0&retries=0&underruns=0" +
            "&mic1=17&mic2=2&ref=3&clean=4&clips=0&wakes=0&listening=false&volume=5"
        assertEquals(400, call("/api/control", admin, "action=volume&value=61").statusCode())
        assertEquals(400, call("/api/control", admin, "action=play&track=bad").statusCode())
        val start = mapper.readTree(call("/api/control", admin, "action=play&track=$id").body())
        assertEquals(id, start["selected"].asString())
        val gen = start["generation"].asInt()
        val target = String(call("/api/sync", device, report).body()).split(' ')
        assertEquals(listOf("$gen", "1", "5"), target.take(3))
        assertEquals(id, target.last())
        val paused = mapper.readTree(call("/api/control", admin, "action=pause").body())
        assertEquals(gen, paused["generation"].asInt())
        assertFalse(paused["playing"].asBoolean())
        assertTrue(paused["online"].asBoolean())
        assertEquals(17, paused["device"]["mic1"].asInt())
        assertEquals(400, call("/api/sync", device, report.replace("mic1=17", "mic1=-2")).statusCode())
        assertEquals(200, call("/api/control", admin, "action=stop").statusCode())
        assertTrue(String(call("/api/sync", device, report).body()).endsWith(" -"))
        assertEquals(409, call("/api/control", admin, "action=resume").statusCode())
    }
}
