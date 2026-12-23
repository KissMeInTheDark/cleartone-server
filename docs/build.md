# 构建、校验与发布

[English](build.en.md) · [部署](deploy.md) · [资源实测](performance.md) · [工作流](../.github/workflows/ci.yml)

## 下载哪个文件

普通用户从公开仓库 **Releases** 下载 `cleartone-server-0.3.0-compose.zip` 和 `SHA256SUMS` 即可，无需 GitHub 账号。已发布附件不受 Actions 临时产物的保留期限制。

| 附件 | 用途 |
| --- | --- |
| `cleartone-server-版本号-compose.zip` | Linux 容器部署。含两种架构的程序、运行时 Dockerfile、配置示例、导入工具和中英说明 |
| `cleartone-linux-amd64` | 64 位 x86 Linux 单文件程序 |
| `cleartone-linux-arm64` | 64 位 ARM Linux 单文件程序 |
| `cleartone-windows-amd64.exe` | 64 位 x86 Windows 单文件程序 |
| `GO-LICENSE.txt` | 二进制随附的 Go 许可，再分发时保留 |
| `SHA256SUMS` | 上述五个文件的摘要 |

三个程序均含管理页。需要自动将普通音频转码时选 Compose。GitHub 的 **Source code** 提供可自行编译的源码。校验下载文件后再运行。下载了全部文件时在下载目录运行 `sha256sum -c SHA256SUMS`。只下载了部署包可用 `sha256sum -c SHA256SUMS --ignore-missing` 并确认对应 ZIP 显示 OK。PowerShell 用户可用 `Get-FileHash .\*-compose.zip -Algorithm SHA256` 与 `Get-Content .\SHA256SUMS` 中的同名项核对。

## 在自己的 Fork 自动构建

1. 在 GitHub 点 **Fork → Create fork**，进入自己的仓库，检查并启用 **Actions**。选择 **Server, Compose & Release → Run workflow**，选择分支。推送分支和提交 PR 也会运行校验。
2. 根目录 `VERSION` 是程序和压缩包共同的版本号，使用三段数字。只给自己打包可保持默认值。变更程序或页面后提交到自己的分支即可重新构建。地址、密钥、音频和 `.env` 留在部署主机。
3. 确认运行摘要中的提交正确且校验通过，在 **Artifacts → cleartone-server** 下载并解开外层归档。里面有表中六个文件。Actions 下载需登录，保留期设置为 14 天。公开长期下载使用下方的标签发布流程。

## 下载源码，在本机生成同样的附件

从 **Code → Download ZIP** 或 Releases 的 **Source code** 获取源码并解压。在有 Docker Buildx 的主机进入 `Dockerfile` 所在目录运行。首次构建需联网获取镜像和软件包。

~~~sh
docker buildx build --target assets --output type=local,dest=dist .
~~~

`dist/` 包含本次构建资产。请用空目录接收，避免混入之前的构建。只想从源码启动服务也可直接运行 `docker compose up -d --build --wait`。完成后按[部署手册](deploy.md)查看密钥和挂载音频。

## 原生开发

CI 使用 Go 1.27.5 和 Python 3。服务只使用 Go 标准库。完整打包与导入测试需要 Python 3.10+，Windows 可把 `python3` 换成 `python`。

~~~sh
go test -count=1 ./...
go vet ./...
python3 -m unittest discover -s tests -p 'test_*.py' -v
python3 tools/package_release.py
~~~

支持竞态检测的开发机还可运行 `go test -race -count=1 ./...`。仅构建当前平台可用 `go build -trimpath -buildvcs=false -o cleartone-server .`，Windows 输出名加 `.exe`。用 `--version` 验证版本。打包脚本关闭 CGO、裁剪路径和版本控制信息，仅从明确列出的文件生成部署包。不同批次的 ZIP 时间戳可能不同，请使用同批校验文件。

## 在自己的仓库发布

维护者先核对目标提交和分支验证结果。设置未使用过的 `VERSION`，提交并推送。假设文件内容为 `0.3.0`，且你自己的仓库还没有此标签，在对应提交上运行以下命令。

~~~sh
git tag v0.3.0
git push origin v0.3.0
~~~

只有推送 `v*` 标签才会尝试发布。流水线核对版本，执行 Go 竞态检查、扫描测试、源码和部署包两条安装路径、只读静音文件转码、索引复用、密钥持久化及浏览器交互。发布任务重新校验标签指向和同批 SHA-256，使用 GitHub 自动令牌创建 Release。一般验证只有读权限，发布需要仓库允许工作流写入内容。无需个人令牌。发布后请勿移动标签，修复时增加版本号。
