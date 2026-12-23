# 第三方组件 / Third-party software

原创代码使用 [0BSD](LICENSE)。服务端仅链接 Go 标准库。发布附件和部署包随附工具链的 `GO-LICENSE.txt`，再分发二进制时请一并保留。容器内同一文件位于 `/app/GO-LICENSE.txt`。构建与运行镜像见 [Dockerfile](Dockerfile)。

容器通过系统包管理器安装 Python、FFmpeg、libopus 和 curl，测试按需安装 Playwright 和 psutil。各组件及基础镜像保留各自许可。代码仓库和发布包未附带媒体或这些外部程序。请核对实际分发的构建及媒体授权。

Original code uses [0BSD](LICENSE). The server links only the Go standard library. Keep the bundled `GO-LICENSE.txt` with redistributed binaries. The container also provides it at `/app/GO-LICENSE.txt`. See the [Dockerfile](Dockerfile) for image details.

Python, FFmpeg, libopus and curl are installed from OS packages in the container. Playwright and psutil are optional test tools. All retain their own terms. No media or external tools are bundled in the source or release archive. Check the terms of the builds and media you distribute.
