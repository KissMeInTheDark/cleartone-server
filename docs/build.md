# 生成 JAR、部署包和 GitHub Release

[English](build.en.md) · [部署和配置](deploy.md) · [返回](../README.md)

## 我需要下载哪个文件

| 文件 | 用途 |
| --- | --- |
| `cleartone-server-0.2.0-compose.zip` | 普通用户首选。解压后使用 Docker Compose，内有完整 JAR、运行时 Dockerfile、配置模板、扫描脚本和安装手册 |
| `cleartone.jar` | 使用 Java 25 直接运行的完整应用，含管理页面。普通媒体自动转换依赖 Compose 中的工具 |
| `SHA256SUMS` | 前两个文件的 SHA-256 完整性校验清单 |
| GitHub Source code | 开发源码，供自行构建。不是已完成的部署包 |

## 方式一 · 在自己的 Fork 里运行工作流

1. 登录 GitHub，在服务端仓库点 **Fork → Create fork**。进入自己仓库的 **Actions**，按需检查并启用工作流。
2. 如需改变构建版本，修改根目录 `VERSION`，仅保留一行三段数字，如 `0.2.0`。保持默认也能直接出包。媒体目录、监听地址和密钥属于安装环境，打包时不需要填写。请勿将 `.env` 和原始音频推到 GitHub。
3. 提交修改会触发 **Server, Compose & Release**。也可从 Actions 选择该工作流，再点 **Run workflow**，选择目标分支。
4. 在运行摘要核对提交，等待测试和打包通过。下载 **Artifacts → cleartone-server**，解开外层下载文件得到上述三项资产。再解开其中的 `-compose.zip` 即可部署。普通构建默认保留 14 天，下载 Actions 资产需要登录。普通分支和手动运行不发布 Release。
5. 若要在自己的 Fork 创建公开版本，按下方“发布”步骤推送与 `VERSION` 匹配的标签。Fork 的工作流只会在自己的仓库内运行。

## 方式二 · 下载源码，在本机用 Docker 输出

从 **Code → Download ZIP** 获取源码，在解压后的仓库根目录运行。如果你从 Releases 下载 Source code，也可用相同步骤。无须本地 JDK、Python 或 Git。

~~~sh
docker buildx build --target assets --output type=local,dest=dist .
~~~

构建时需要访问基础镜像、Gradle 分发站、插件门户与 Maven Central。输出位于 `dist/`。从源码直接 `docker compose up -d --build --wait` 也可以运行，单独输出资产才需要上面的命令。

## 方式三 · 使用本机开发工具

本机安装 Java 25 和 Python 3.10+。Gradle Wrapper 自带版本和分发校验值，无需全局安装 Gradle。项目使用 Kotlin 2.4.21 和 Spring Boot 4.2.0。

~~~sh
./gradlew test bootJar
python3 -m unittest discover -s tests -p 'test_*.py' -v
python3 tools/package_release.py
cd dist
sha256sum -c SHA256SUMS
~~~

Windows PowerShell 对应命令如下。

~~~powershell
.\gradlew.bat test bootJar
python -m unittest discover -s tests -p "test_*.py" -v
python tools/package_release.py
Get-FileHash .\dist\cleartone.jar, .\dist\*-compose.zip -Algorithm SHA256
Get-Content .\dist\SHA256SUMS
~~~

脚本从 `build/libs/cleartone.jar` 检查主入口、版本和 Web 资源，并按清单打包。不同环境生成的 ZIP 时间戳可能不同。使用同批清单校验，包内 JAR 与独立 JAR 应完全相同。

## 发布

仓库维护者先核对 Actions 的验证结果和准备发布的提交，确保 `VERSION` 为新版本，标签未被使用。以下仅以首次发布自己的 `0.2.0` 为例。

~~~sh
git tag v0.2.0
git push origin v0.2.0
~~~

`v*` 标签触发测试，版本不匹配会被拒绝。工作流在隔离目录只用部署 ZIP 安装，验证只读挂载、静音文件转码、索引更新、密钥持久化及浏览器交互。发布任务从同一次工作流取得已验证资产，重核摘要，通过 GitHub 自动令牌创建 Release。普通测试任务只有只读权限。组织策略须允许发布任务写入仓库内容，无需添加个人访问令牌。不要强行移动已发布的标签，修复请用下一版本。
