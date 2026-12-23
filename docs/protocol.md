# 单音箱 HTTP 协议

[English](protocol.en.md) · [部署](deploy.md) · [项目入口](../README.md)

服务根路径与 Web 页同源。只有管理页的静态文件和 `GET /health` 可匿名访问。其余请求使用 `Authorization: Bearer <对应密钥>`，不要放入 URL。POST 请求使用 `application/x-www-form-urlencoded`。没有设备注册、用户录音、文件上传或任意网址代理接口。

## 管理端

`GET /api/state` 和成功的 `POST /api/control` 均返回 JSON 快照。每份快照带 `catalogVersion`，由有序的曲目 ID、时长和标题计算，格式为 64 位小写十六进制。首次请求或页面重新登录时不带版本，获得完整 `tracks`。后续两个端点都可以发 `X-ClearTone-Catalog: <已持有的版本>`。

版本一致时响应省略 `tracks`，保留本地列表并更新设备、扫描和播放状态。版本缺失或不匹配时返回完整数组，空库返回 `[]`，应清除旧列表。这个版本只用于管理页，不能替代音频续传的 `ETag`。设备同步无需新增参数。POST 表单正文最多 4096 字节，重复字段返回 400，过大返回 413，内容类型错误返回 415。

| 字段 | 含义 |
| --- | --- |
| tracks | 曲目列表，每项包含 `id`（原始定长包文件 SHA-256 的 64 位小写十六进制）、`title`、`durationMs` |
| selected / playing / volume | 曲目 ID（空字符串为停止）、期望播放开关和期望音量 |
| generation | 播放代号。点播、重播或停止时改变，暂停、继续与音量保持代号 |
| ageMs / online | 最近报告距今毫秒数，未收到为 −1。五秒内收到过设备报告记为在线 |
| scan | state 为 disabled、pending、running、done、protected 或 error。imported、reused、failed、retained 分别记录新增或更新、复用、失败和保留数 |
| device | 最新设备报告，未收到时为 null。代号不匹配时可能是上一首的状态 |

`POST /api/control` 每次处理一个操作，表单字段如下。

| action | 附加参数 | 结果 |
| --- | --- | --- |
| play | track 为曲目 ID | 从开头播放，重选同一首也会生成新代号 |
| pause / resume | 无 | 保留当前位置。无曲目时返回 409，播放已经结束时请用 play |
| scan | 无 | 仅容器启用，管理员触发异步重扫。重复触发不并发执行。独立模式返回 409 |
| stop | 无 | 清空目标并作废旧代号 |
| volume | value 为 0–60 的整数 | 0 静音，初始为 5。不改曲目位置 |

成功响应表示服务端已记录目标。离线时只保留最新目标，音箱重连后才应用。重复发送 play 会重播，网络超时应先读快照。终曲后设备报告 `ended`，目标保留供重播。音箱手动按键仅影响本地，网页分别展示目标和设备回报。

## 设备端

设备正常约每 500 ms 发出一次 `POST /api/sync`。传输失败退避至最长四秒，不要求音频连接同步断开。所有字段必填。

| 表单字段 | 取值 |
| --- | --- |
| generation / state / error | 已应用的播放代号（初次 0），`idle / buffering / playing / paused / ended / error` 之一，错误码或 `none` |
| bufferedMs / playedMs | 已入队未播放的时长（0–60000）和已提交给音频设备的时长，单位毫秒 |
| retries / underruns | 本轮媒体自动重试和缓冲耗尽次数 |
| mic1 / mic2 / ref / clean | 最近一帧的双麦、硬件回采及 AFE 处理后绝对峰值，各 0–32768。无法从这些异步峰值反推出精确回声消除量 |
| clips / wakes | 开机以来原始通道削顶样本数、已确认唤醒次数 |
| listening / volume | 本地唤醒收听窗口是否开启，0 或 1。当前音量 0–60 |

响应为一行 ASCII 文本，六个字段以单个空格分隔，无行尾换行。

~~~text
generation play volume transportRevision volumeRevision id
~~~

`play` 为 0 或 1。空曲目以 `-` 表示。网络轮询单线程串行执行。播放与音量分别携带修订号，重复收到相同目标不会反复撤销本地按键。设备重新启动后重新应用服务端当前目标，可能从曲首开始。服务端进程重启会重新生成播放代号并进入停止状态。

## 数据连接

- `GET /api/media/{id}` 首次返回 200、`Content-Length`、`ETag: "{id}"` 与连续的 120 字节 Opus 包。单包 20 ms，单声道，解码为 24 kHz。体积约 21.6 MB/小时。
- 按完整入队包数乘以 120 计算 N。续传请求带 `Range: bytes=N-` 与原始 `If-Range`。只接受 206、相同 ETag、`Content-Range: bytes N-(末字节)/总长` 与准确的剩余长度。网络截断留下的半包丢弃。
- 400 表示参数无效，401 表示密钥不匹配，404 表示未知资源，409 表示文件已变化或没有当前曲目，412 表示续传版本缺失或不一致，416 表示位置或范围形式错误。408、425、429、5xx 和临时传输故障由固件重试。
- 扫描器按内容计算摘要并原子发布新索引。运行中的服务按索引变化刷新，读取前检查成品的标识、时间和大小。不要直接改写数据卷。独立程序模式在启动时索引已准备的定长包。
