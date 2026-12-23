package audio.cleartone

import io.swagger.v3.oas.annotations.Operation
import io.swagger.v3.oas.annotations.Parameter
import io.swagger.v3.oas.annotations.tags.Tag
import org.springframework.http.HttpStatus
import org.springframework.stereotype.Service
import org.springframework.web.bind.annotation.GetMapping
import org.springframework.web.bind.annotation.PostMapping
import org.springframework.web.bind.annotation.RequestParam
import org.springframework.web.bind.annotation.RestController
import org.springframework.web.server.ResponseStatusException
import java.util.concurrent.ThreadLocalRandom

/** 只保存最后一次设备状态，电平均为绝对峰值，不接收 PCM。 */
data class Device(
    val generation: Int, val state: String, val error: String, val bufferedMs: Int,
    val playedMs: Int, val retries: Int, val underruns: Int, val mic1: Int, val mic2: Int,
    val ref: Int, val clean: Int, val clips: Int, val wakes: Int, val listening: Boolean, val volume: Int
)

/** 将目标与实测值分开，允许控制连接和数据连接独立恢复。 */
data class Snapshot(
    val tracks: List<Track>, val selected: String, val playing: Boolean, val volume: Int,
    val generation: Int, val online: Boolean, val ageMs: Long, val device: Device?, val scan: ScanStatus
)

/** 单设备命令邮箱。临界区内只更新不可变快照，不执行文件或网络操作。 */
@Service
class Control(private val library: Library, private val scanner: MediaScan) {
    private var selected = ""
    private var playing = false
    private var volume = 5
    private var generation = ThreadLocalRandom.current().nextInt(1, 1_000_000_000)
    private var transportRevision = generation
    private var volumeRevision = generation
    private var lastReport = 0L
    private var device: Device? = null

    /** 使用单调时钟判断最近是否收到设备主动心跳。 */
    @Synchronized
    fun state(): Snapshot {
        val age = if (device == null) -1L else (System.nanoTime() - lastReport) / 1_000_000
        return Snapshot(library.tracks, selected, playing, volume, generation, age in 0..5000, age, device, scanner.status)
    }

    /** 切歌或停止使旧数据失效，暂停与调音量保留媒体游标。 */
    @Synchronized
    fun change(action: String, track: String?, value: Int?): Snapshot {
        when (action) {
            "scan" -> scanner.request()
            "play" -> {
                if (track == null || library.tracks.none { it.id == track }) reject()
                selected = track
                playing = true
                generation++
                transportRevision++
            }
            "stop" -> {
                selected = ""
                playing = false
                generation++
                transportRevision++
            }
            "pause", "resume" -> {
                if (selected.isEmpty()) throw ResponseStatusException(HttpStatus.CONFLICT)
                playing = action == "resume"
                transportRevision++
            }
            "volume" -> {
                if (value == null || value !in 0..60) reject()
                volume = value
                volumeRevision++
            }
            else -> reject()
        }
        return state()
    }

    /** 即使收到旧曲目的最后一条报告也不会改写播放目标，回应始终携带最新代号。 */
    @Synchronized
    fun sync(report: Device): String {
        if (report.state !in setOf("idle", "buffering", "playing", "paused", "ended", "error") ||
            !report.error.matches(Regex("[a-z0-9_]{1,48}")) || report.volume !in 0..60 ||
            report.bufferedMs !in 0..60000 || report.generation < 0 ||
            minOf(report.playedMs, report.retries, report.underruns, report.clips, report.wakes) < 0 ||
            listOf(report.mic1, report.mic2, report.ref, report.clean).any { it !in 0..32768 }) reject()
        device = report
        lastReport = System.nanoTime()
        return "$generation ${if (playing) 1 else 0} $volume $transportRevision $volumeRevision ${selected.ifEmpty { "-" }}"
    }

    /** 对错误请求统一返回 400，不回显输入。 */
    private fun reject(): Nothing = throw ResponseStatusException(HttpStatus.BAD_REQUEST)
}

/** 浏览器控制面与设备轮询使用独立权限。 */
@RestController
@Tag(name = "音箱管理")
class ControlController(private val control: Control) {
    /** 查看曲库、目标以及设备确认值。 */
    @GetMapping("/api/state")
    @Operation(summary = "读取管理快照")
    fun state(): Snapshot = control.state()

    /** 管理员发送单条命令。 */
    @PostMapping("/api/control", consumes = ["application/x-www-form-urlencoded"])
    @Operation(summary = "播放、暂停、继续、停止、调节音量或重扫曲库")
    fun change(
        @Parameter(description = "play、pause、resume、stop、volume、scan") @RequestParam action: String,
        @Parameter(description = "播放必填，曲目内容标识") @RequestParam(required = false) track: String?,
        @Parameter(description = "调节音量时必填，范围 0–60") @RequestParam(required = false) value: Int?
    ): Snapshot = control.change(action, track, value)

    /** 每次只能提交数字摘要和状态码，响应是一行带版本号的目标。 */
    @PostMapping("/api/sync", consumes = ["application/x-www-form-urlencoded"], produces = ["text/plain"])
    @Operation(summary = "交换设备诊断值与播放目标")
    fun sync(
        @Parameter(description = "设备应用的播放代号") @RequestParam generation: Int,
        @Parameter(description = "实际播放状态") @RequestParam state: String,
        @Parameter(description = "最近错误码，无错误为 none") @RequestParam error: String,
        @Parameter(description = "缓存毫秒数") @RequestParam bufferedMs: Int,
        @Parameter(description = "媒体进度毫秒数") @RequestParam playedMs: Int,
        @Parameter(description = "网络重试次数") @RequestParam retries: Int,
        @Parameter(description = "播放断供次数") @RequestParam underruns: Int,
        @Parameter(description = "第一麦克风峰值") @RequestParam mic1: Int,
        @Parameter(description = "第二麦克风峰值") @RequestParam mic2: Int,
        @Parameter(description = "硬件回采峰值") @RequestParam ref: Int,
        @Parameter(description = "处理后峰值") @RequestParam clean: Int,
        @Parameter(description = "输入削顶累计数") @RequestParam clips: Int,
        @Parameter(description = "已确认唤醒次数") @RequestParam wakes: Int,
        @Parameter(description = "是否处于本地收听窗口") @RequestParam listening: Boolean,
        @Parameter(description = "实际音量 0–60") @RequestParam volume: Int
    ): String = control.sync(Device(generation, state, error, bufferedMs, playedMs, retries,
        underruns, mic1, mic2, ref, clean, clips, wakes, listening, volume))
}
