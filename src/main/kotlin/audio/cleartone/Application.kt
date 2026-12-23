package audio.cleartone

import jakarta.servlet.FilterChain
import jakarta.servlet.http.HttpServletRequest
import jakarta.servlet.http.HttpServletResponse
import org.springframework.boot.autoconfigure.SpringBootApplication
import org.springframework.boot.runApplication
import org.springframework.core.env.Environment
import org.springframework.stereotype.Component
import org.springframework.web.filter.OncePerRequestFilter
import java.security.MessageDigest

/** 无数据库的单音箱控制服务，重启后保持停止，避免无人操作时突然发声。 */
@SpringBootApplication(proxyBeanMethods = false)
class Application

/** 从外部环境读取密钥与只读媒体目录。 */
fun main(args: Array<String>) {
    runApplication<Application>(*args)
}

/** 设备只能拉流和交换遥测，管理端只能读取状态和修改播放目标。 */
@Component
class Access(env: Environment) : OncePerRequestFilter() {
    private val admin = env.getRequiredProperty("CT_ADMIN_KEY")
    private val device = env.getRequiredProperty("CT_DEVICE_KEY")

    init {
        val format = Regex("[A-Za-z0-9_-]{32,96}")
        require(admin != device && format.matches(admin) && format.matches(device)) {
            "必须配置两把不同的管理与设备密钥，使用 32 至 96 位 URL 安全字符"
        }
    }

    /** 对所有路由实施白名单，禁止缓存命令、内联脚本、跨站嵌入和不明 API。 */
    override fun doFilterInternal(req: HttpServletRequest, res: HttpServletResponse, chain: FilterChain) {
        res.setHeader("X-Content-Type-Options", "nosniff")
        res.setHeader("Cache-Control", "no-store")
        res.setHeader("Referrer-Policy", "no-referrer")
        res.setHeader("Content-Security-Policy",
            "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
        val uri = req.requestURI
        val key = when (uri) {
            "/", "/index.html", "/app.js", "/style.css", "/speaker.svg", "/health" -> null
            "/api/state", "/api/control" -> admin
            "/api/sync" -> device
            else -> if (uri.matches(Regex("/api/media/[a-f0-9]{64}"))) device else {
                res.status = 404
                return
            }
        }
        if (key != null) {
            val supplied = req.getHeader("Authorization").orEmpty()
            if (!MessageDigest.isEqual("Bearer $key".toByteArray(), supplied.toByteArray())) {
                res.status = 401
                return
            }
        }
        chain.doFilter(req, res)
    }
}
