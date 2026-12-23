# 部署与日常维护

[English](deploy.en.md) · [项目入口](../README.md) · [导入工具](import.md)

## 1. 准备

使用安装了 Docker Engine、支持 `up --wait` 的 Docker Compose v2 和 Python 3.10+ 的主机。Docker Desktop 使用 Linux 容器。首次构建要能访问 Docker Hub、Gradle 分发站、插件门户和 Maven Central。转码在主机上独立执行。运行服务和登录空曲库均无需 FFmpeg。

~~~sh
docker compose version
python tools/setup.py
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
curl -fsS http://127.0.0.1:8080/health
~~~

返回 `ok` 表示应用可以响应。空目录仍然健康。页面位于同一个端口的根路径，使用本机 `.env` 内的管理密钥。不要在工单里粘贴 `docker compose config` 输出，完整配置会展开密钥。

## 2. 配置表

| 配置 | 默认值和约束 | 生效方式 |
| --- | --- | --- |
| CT_BIND | `127.0.0.1`。局域网实验可改为服务器在隔离网段的单个地址 | 重新创建容器 |
| CT_PORT | 8080，主机可用的 TCP 端口 | 重新创建容器 |
| CT_ADMIN_KEY | 初始化脚本独立随机生成，32–96 个字母、数字、下划线或短横线 | 重新创建容器后网页登录 |
| CT_DEVICE_KEY | 同样格式，与管理密钥必须不同。仅设备使用 | 重新创建容器并重新烧写设备 |
| CT_MEDIA_GID | POSIX 初始化时取当前主组，其他平台默认 10001。服务进程 UID 为 10001 | 确认组读和目录遍历权限，再重新创建容器 |
| CT_MEDIA | Compose 固定为容器内 `/media`，直接启动 JAR 默认工作目录的 `media` | 单独运行 JAR 时可改，重新启动 |

`tools/setup.py` 首次创建 `media/` 与 `.env`，已有环境文件不覆盖。保护主机和备份权限，容器管理员可读取环境变量。Linux 导入的成品权限为 0640，执行初始化和导入应使用同一个用户。若组不同，按需修正媒体所属组与目录遍历权限，避免全局放开写权限。新增曲目后 `docker compose restart server`。修改 `.env` 后用 `docker compose up -d --force-recreate --wait`。两者均会清空播放目标。

## 3. 让音箱访问

**推荐使用受信任的 HTTPS 反向代理。** 宿主机代理可转发至回环端口。下面是已配置好证书的 Nginx 站点中的位置片段，示例不负责申请证书。限制访问来源。不要记录认证头和请求体。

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

保留 `ETag`、`Content-Length` 和 `Content-Range`，禁止对音频重新编码或重定向。设备填域名对应的源地址，不带路径。确认板子能解析域名、校时并验证证书链。HTTPS 域名下控制台和 API 同源。

**隔离网络实验** 可在本机 `.env` 中只将 `CT_BIND` 换成服务器的测试网卡地址，限制主机防火墙允许的来源，重新创建容器。在固件中显式开启 `ALLOW_HTTP`，填服务器地址与端口。HTTP 会暴露密钥和媒体，禁止在公共网络使用。设备上的回环地址指向它自己。

## 4. 编译和本地调试

Java 25，Gradle 9.7.1 Wrapper，Kotlin 2.4.21，Spring Boot 4.2.0。Linux / macOS 执行下列命令，Windows 对应 `.\gradlew.bat test bootJar`。用 IDE 的环境变量设置两把密钥，或只加载本机初始化工具生成且自己检查过的配置。JAR 不会自动读取 `.env`。

~~~sh
./gradlew test bootJar
python3 -m unittest discover -s tests -p 'test_*.py' -v
set -a
. ./.env
set +a
java -jar build/libs/cleartone.jar --server.address=127.0.0.1
~~~

单独启动 JAR 请先停止同端口容器。`CT_BIND` 和 `CT_PORT` 是 Compose 端口映射，JAR 使用 Spring `--server.address` 与 `--server.port`。管理页面不需要 Node 构建。容器编译阶段使用 JDK，运行阶段只复制 JAR，代码与媒体均只读，临时文件位于内存挂载。

## 5. 更新、恢复和排查

先停止播放，记录当前提交和镜像 ID，独立备份 `.env`、`media/` 及反向代理配置。拉取已审核的提交，执行 `docker compose up -d --build --wait`。回退时可在单独工作目录检出之前的提交，恢复私有配置和媒体后重建。避免两个实例同时控制同一台设备。`docker compose down` 停止容器，保留本机媒体和配置。不要将备份加入仓库。

| 现象 | 检查 |
| --- | --- |
| 服务无法启动 | `docker compose logs --tail=100 server`。检查两把密钥不同、挂载目录可读、每个 `.ct` 长度为正且是 120 的倍数 |
| 401 或音箱离线 | 核对密钥角色、主机监听、代理头、DNS、校时、证书、信号强度和串口 `sync` 状态 |
| 管理页可见但没有声音 | 检查设备最近回报时间、播放代号、静音或按键暂停、是否仍在等待足够缓存。浏览器不会出声 |
| 反复断供 | 比较 `bufferedMs`、`retries` 和 `underruns`，检查代理是否改变编码、长度或范围响应。媒体变更应先停止，再重新索引 |
| 无法读取已导入文件 | 核对 `media/` 实际路径、容器 UID 与媒体组。检查是否为普通文件及文件系统是否支持硬链接 |
