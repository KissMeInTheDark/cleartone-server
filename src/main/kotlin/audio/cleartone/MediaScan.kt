package audio.cleartone

import org.slf4j.LoggerFactory
import org.springframework.boot.context.event.ApplicationReadyEvent
import org.springframework.context.event.EventListener
import org.springframework.core.env.Environment
import org.springframework.http.HttpStatus
import org.springframework.stereotype.Service
import org.springframework.web.server.ResponseStatusException

/** 扫描状态只包含汇总计数，不向浏览器泄漏主机路径或转码进程输出。 */
data class ScanStatus(
    val state: String, val imported: Int = 0, val reused: Int = 0, val failed: Int = 0, val retained: Int = 0
)

/** 容器内启动固定的导入工具，独立 JAR 在没有工具时保持现有的定长包模式。 */
@Service
class MediaScan(env: Environment) {
    private val logger = LoggerFactory.getLogger(MediaScan::class.java)
    private val enabled = env.getProperty("CT_MANAGED") == "1"
    @Volatile
    var status = ScanStatus(if (enabled) "pending" else "disabled")
        private set

    /** 服务进入就绪状态后再扫描，长篇音频转码期间仍可登录和访问上一次的索引。 */
    @EventListener(ApplicationReadyEvent::class)
    fun onReady() {
        if (enabled) request()
    }

    /** 重复点击只保留一个正在运行的任务，扫描器本身还持有跨进程的文件锁。 */
    @Synchronized
    fun request() {
        if (!enabled) throw ResponseStatusException(HttpStatus.CONFLICT)
        if (status.state == "running") return
        status = ScanStatus("running")
        Thread.startVirtualThread {
            status = try {
                execute()
            } catch (_: java.io.IOException) {
                ScanStatus("error")
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
                ScanStatus("error")
            }
            logger.info("曲库扫描结束 {}", status)
        }
    }

    /** 仅解析预定义字段，不传入网页参数、运行时密钥或凭据文件内容。 */
    private fun execute(): ScanStatus {
        val command = ProcessBuilder("/usr/local/bin/cleartone", "scan")
        command.environment().apply {
            remove("CT_ADMIN_KEY")
            remove("CT_DEVICE_KEY")
        }
        val child = command.redirectErrorStream(true).start()
        try {
            val result = child.inputStream.bufferedReader().useLines { lines ->
                lines.lastOrNull { it.startsWith("scan ") }
            }
            if (child.waitFor() != 0 || result == null) return ScanStatus("error")
            val counts = Regex("([a-z_]+)=([0-9]+)").findAll(result)
                .associate { it.groupValues[1] to (it.groupValues[2].toIntOrNull() ?: 0) }
            return ScanStatus(
                if (counts["protected"] == 1) "protected" else "done",
                counts["imported"] ?: 0, counts["reused"] ?: 0,
                counts["failed"] ?: 0, counts["retained"] ?: 0
            )
        } finally {
            if (child.isAlive) child.destroy()
        }
    }
}
