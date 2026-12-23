# ClearTone Server

简体中文 · [English](README.en.md) · [部署手册](docs/deploy.md) · [导入媒体](docs/import.md) · [设备协议](docs/protocol.md) · [进度](docs/progress.md)

**为无屏网络音箱提供本地音频库、可续传的音频流和手机 / 桌面管理页。** 一套服务管理一台音箱。配套固件为同一 GitHub 账号下的 `cleartone-firmware`。第一阶段优先验证拾音、播放中唤醒、回声控制和播放连续性。

## 为什么开发

听书时最影响体验的常常是中断。网络停了几秒、音箱误以为有人叫它、或者切换曲目时上一首突然又响起来，单看网页按钮很难分辨原因。ClearTone 将设备上报的播放位置、缓冲余量、唤醒与重试计数放在一起，管理员可以核对每次操作是否到达音箱。

音箱本地完成识别和回声处理，服务端负责媒体和控制。即使控制连接短暂中断，设备仍能消费已缓存的音频。服务端不接收原始麦克风录音，运行时不需要大模型、外部语音服务或数据库。

## 三步启动

先安装 Docker Engine 与 Docker Compose v2，以及 Python 3.10+。在仓库根目录执行，Linux 可将 `python` 换为 `python3`。

~~~sh
python tools/setup.py
docker compose up -d --build --wait
docker compose ps
~~~

1. 在服务器本机打开 [管理页](http://127.0.0.1:8080/)，用新建的本地 `.env` 中的 `CT_ADMIN_KEY` 登录。脚本不会显示密钥，再次执行保留原配置。默认只监听回环地址。
2. 在服务器上安装带 libopus 的 FFmpeg。准备有权使用的本地文件，运行 `python tools/prepare.py "chapter.wav" --title "第一章"`，再执行 `docker compose restart server` 重新索引。空曲库也能登录。详见[媒体导入](docs/import.md)。
3. 按[部署手册](docs/deploy.md)设置可达的 HTTPS 入口，或在隔离测试网显式开启 HTTP。把源地址、Wi-Fi 和 `CT_DEVICE_KEY` 写入固件的 `menuconfig` 后烧录。不要把管理员密钥给设备。打开管理页选曲并核对在线状态、播放代号与实际进度。

## 管理界面

页面由 JAR 内置，支持中文和英文切换、键盘操作、窄屏布局和深色偏好。登录密钥只在页面内存中，刷新后重新输入。网页控制音箱，浏览器本机不会播放音频。

![控制台桌面预览，使用模拟设备指标](docs/desktop.png)

[查看手机布局](docs/mobile.png) · 截图来自真实运行的服务，设备电平、曲目与播放进度使用测试数据。

| 能力 | 第一期范围 |
| --- | --- |
| 曲库 | 只读挂载 `media/`，启动时按内容生成标识并去重，支持中文标题。以本地工具导入，页面没有上传接口 |
| 播放 | 单曲点播、同曲重播、暂停、继续、停止、调音量。24 kHz 单声道 Opus，48 kbit/s，20 ms 一包，按完整包续传 |
| 诊断 | 双麦、回采与处理后电平，唤醒与削顶次数，接收余量、已播进度、重试、断供和错误码。最后一条报告仅保存在内存 |
| 适配 | Waveshare ESP32-S3-AUDIO-Board v1.1 N16R8，ES7210 + ES8311，使用配套固件。其他硬件和量产稳定性尚待验证 |
| 不支持 | 对话模型、ASR、TTS、自动语义控制、在线音乐搜索、第三方账号、云端存储、跨重启书签、自动连章、配网应用、固件 OTA、多音箱与多用户权限 |

服务端重启会清空控制状态并发出停止目标。缓存让有限时长的网络波动更容易恢复，实际能支撑多久取决于当时已缓冲的内容，详情见[协议与故障行为](docs/protocol.md)。

## 工程

- 技术栈为 Kotlin、Spring Boot 4、Java 25、Gradle Wrapper 与原生 HTML/CSS/JS。服务端和页面一起构建。Docker Compose 默认部署单容器。所有构建依赖来自公共渠道。
- 本地编译运行、配置、升级、回退、排查见[部署手册](docs/deploy.md)。CI 运行实际 HTTP 测试、导入测试、镜像构建、容器健康检查与浏览器操作。
- [进度和实测边界](docs/progress.md) · [开发和贡献](CONTRIBUTING.md) · [安全与隐私](SECURITY.md) · [第三方组件](NOTICE.md)
- **开发声明**　OpenAI Codex（GPT-6）负责整体协调、服务开发、集成、测试和文档。GPT-6.3 Astra（high）协作实现 Web、媒体处理和设备模块。开发使用的模型不参与运行。原创代码采用 [0BSD](LICENSE)。
