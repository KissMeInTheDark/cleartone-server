# ClearTone 服务部署与维护

[English](deploy.en.md) · [音频导入与支持格式](import.md)

## 1. 下载和启动

推荐从服务器仓库 **Releases** 下载 `cleartone-server-版本号-compose.zip`。它包含 Linux `amd64` 和 `arm64` 两个 Go 程序、Compose、运行镜像配方、扫描工具和空的 `audio/`。BuildKit 自动选择镜像架构。GitHub 自动生成的 Source code 是源码。校验可在下载目录执行 `sha256sum -c SHA256SUMS --ignore-missing`，或用 PowerShell `Get-FileHash 文件名 -Algorithm SHA256` 对比发布页清单。

**主机只需要可以运行 Linux 容器的 Docker 和 Compose v2**，支持 `up --wait`。首次构建需要从 Docker Hub 和 Ubuntu 软件源下载基础镜像和工具。容器已包含管理页、Python、FFmpeg 和 libopus。Go 服务常驻，扫描与转码工具按需运行。离线主机需要预先在联网环境构建并转移镜像。

1. 解压到长期使用的目录，进入 `compose.yaml` 所在目录。需要时先按下节指定已有音乐目录。
2. 运行以下命令。第二条会在自己的终端显示两把密钥，不要分享输出。

~~~sh
docker compose up -d --build --wait
docker compose exec server cleartone keys
~~~

3. 在服务器本机访问 [管理页](http://127.0.0.1:8080/)。使用 `CT_ADMIN_KEY` 登录。把 `CT_DEVICE_KEY` 的值填到固件包本机 `device.ini` 的 `device_key`。只给设备后者。
4. 默认端口只允许服务器本机访问。音箱和手机接入请按第 3 节配置。空目录也可以启动。进入“曲目”查看扫描摘要，点播后核对实际回报。

## 2. 外挂只读目录

将普通音频放在 `compose.yaml` 旁的 `audio/` 中，或新建 `.env`（可复制 `.env.example`）指向宿主机现有目录。只要主机和容器有读取权，无需赋予写权限。

~~~text
audio/
├── 故事集/
│   ├── 001 开篇.m4a
│   └── 002 第二章.mp3
└── 自然课/
    └── 第一课.flac
~~~

示例只需选用自己系统对应的一行路径。Windows 使用正斜线并在 Docker Desktop 允许共享相应文件夹。

~~~dotenv
CT_AUDIO_DIR=/srv/audiobooks
# CT_AUDIO_DIR=E:/Audiobooks
~~~

- 挂载后，服务开始监听时自动启动后台递归扫描。接受常见 MP3、M4A、AAC、WAV、FLAC、OGG、Opus 等文件，详细边界见[导入手册](import.md)。文件名决定标题，按相对路径排序，建议章节号补零。
- `/source` 只读。原文件、目录名和时间戳不需要修改。转码文件保存在命名卷 `library` 中的 `/data/tracks/`，索引在 `/data/library.tsv`，增量缓存为 `/data/.scan-v1.json`。首次自动生成的密钥保存在同卷 `/data/credentials`。卷含私有数据，妥善保护。转码音频约 21.6 MB/小时，另外预留临时文件与历史成品空间。
- **新增或修改曲目**后，点网页“重新扫描”，或运行 `docker compose exec server cleartone scan`。页面触发时显示任务摘要，命令行触发时在终端显示摘要。两种方式都无需重启。扫描完全结束才发布新列表，首次大库导入请等待。
- **改变挂载或端口**后，执行 `docker compose up -d --force-recreate --wait`。重建后会自动扫描并复用未变化文件。服务重启会清除播放目标。
- **空目录保护**避免掉盘时丢失旧列表。确认确实需要清空列表且目录已经为空后才使用 `docker compose exec server cleartone scan --allow-empty`。该操作不删除历史成品。不会自动清理孤立缓存。

## 3. 让设备可达

推荐让受信任的 HTTPS 反向代理转发到回环端口，限制访问来源，不记录认证头或请求体。已配置有效证书的 Nginx 站点可使用下面的位置片段。保留 Range、If-Range、ETag、Content-Length 和 Content-Range，禁止强制转码或重定向。

~~~nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
    proxy_set_header Range $http_range;
    proxy_set_header If-Range $http_if_range;
    proxy_buffering off;
    proxy_cache off;
    gzip off;
}
~~~

**隔离的局域网实验**无需额外安装代理。在 `.env` 设置 `CT_BIND` 为服务器可达的单个测试网卡 IPv4 地址，限制防火墙来源，重新创建容器。设备 `server_url` 填 `http://服务器地址:8080`，`allow_http=1`。不要把回环地址填到音箱。HTTP 会明文传输认证和媒体，禁止暴露到公网。

| 配置 | 默认值与影响 |
| --- | --- |
| CT_AUDIO_DIR | `./audio`。宿主机目录，挂载到 `/source` |
| CT_BIND / CT_PORT | `127.0.0.1` / 8080。主机监听地址与端口 |
| CT_MEDIA_GID | 10001。容器 UID 固定为 10001，需要读取受组权限限制的音频时设置对应数字 GID，并授予源文件组读和目录遍历权限 |
| CT_ADMIN_KEY / CT_DEVICE_KEY | 默认不填，自动随机生成并持久化。若指定须两项同时配置，不可相同，限 32–96 位字母、数字、短横线或下划线。覆盖时数据卷原密钥保留，移除覆盖会恢复原值 |

所有覆盖在重建容器后生效。更换设备密钥后重新刷入配置。`docker compose config` 会展开环境变量，请用 `docker compose config --quiet` 做检查。

## 4. 更新、备份和回退

`docker compose ps` 查看容器状态，`docker compose logs --tail=100 server` 查看脱敏汇总。`docker compose down` 停止并保留命名卷。**不要用 `down -v`**，它会删除密钥、索引与成品。更新前停止播放，备份 `.env`、整个数据卷和原始媒体，记录所用版本、项目名及实际卷名。固定 Compose 项目名为 `cleartone`，若用 `-p` 自定义，请在更新时保持一致。

解压新版本到独立目录，恢复私有配置，检查 `CT_AUDIO_DIR`，使用相同项目名执行 `docker compose up -d --build --wait`。不要覆盖原始媒体或把私密文件放进发布包。回退时使用备份版本及其匹配的数据卷，避免并行运行同名服务。

**从 0.2.0 或 0.3.0 升级到 0.4.0**　保留原项目名、数据卷和两把密钥。新版读取相同的索引和成品，服务地址及密钥不变时，旧固件可以继续轮询。两端均更新至 v0.4.0 后才支持及时接收控制指令。使用反向代理时，请为 `POST /api/sync` 转发可选请求头 `X-ClearTone-Wait`，读取超时需覆盖 500 ms 等待和额外网络耗时。如果原来使用相对目录 `./audio`，在新目录的 `.env` 中把 `CT_AUDIO_DIR` 指向原目录的绝对路径。只解压新包到新目录，避免误用旧 Dockerfile。确认备份后在新目录运行以下命令。使用过 `-p` 时，三条命令均传入相同的项目名。

~~~sh
docker compose config --quiet
docker compose up -d --build --wait
docker compose exec server /app/cleartone-server --version
~~~

最后一条应显示 `0.4.0`。刷新管理页并重新登录，检查曲目数、扫描复用数和设备在线状态。重建期间服务会短暂离线，重启后需要重新点播。

## 5. 常见问题

| 现象 | 排查 |
| --- | --- |
| 启动失败 | 检查 Docker 网络、挂载路径、宿主机端口、密钥是否成对、容器对数据卷是否可写 |
| 空曲库或解析失败 | 检查实际绑定目录与权限、空间、支持格式。查看页面失败数。网络共享、链接、受保护媒体和直播地址不在支持范围 |
| 登录正常但设备离线 | 核对设备密钥、主机端口、DNS、时钟和证书。观察固件串口的 sync 状态 |
| 暂停、断供或播放失败 | 核对上报时间、播放代号、音量、按键状态、缓存及重试。检查代理是否改变了音频传输头 |

## 6. 单独运行 Go 程序

下载与操作系统、架构匹配的程序，校验后放在本机。独立程序已内置管理页，使用系统环境变量，不自动读取 `.env`。先创建 `media/`，直接放入准备好的定长 `.ct` 文件。将 `CT_ADMIN_KEY`、`CT_DEVICE_KEY` 设为两把不同的随机密钥，格式见第 3 节。Linux x86-64 可按下方启动，ARM64 替换为 `cleartone-linux-arm64`。

~~~sh
chmod +x ./cleartone-linux-amd64
./cleartone-linux-amd64
~~~

Windows PowerShell 在配置环境变量后运行 `.\cleartone-windows-amd64.exe`。默认地址为 `127.0.0.1:8080`，调整 `CT_BIND`、`CT_PORT` 后重启生效。`CT_MEDIA` 默认指向当前目录的 `media/`，启动时只读根目录的 `.ct` 文件，增删文件需重启。已有扫描器时可设置 `CT_INDEX` 指向配套清单，索引被原子替换后自动重载。`CT_MANAGED=1` 由容器管理。独立程序不包含转码工具，自动扫描普通音频请使用 Compose。
