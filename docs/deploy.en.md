# Deployment and operations

[简体中文](deploy.md) · [Overview](../README.en.md) · [Import](import.en.md)

## Start

Use Docker Engine with Linux containers, Docker Compose v2 supporting `up --wait` and Python 3.10+. The first build needs Docker Hub, Gradle distributions, the plugin portal and Maven Central. FFmpeg is needed only on the machine preparing tracks.

~~~sh
docker compose version
python3 tools/setup.py
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
curl -fsS http://127.0.0.1:8080/health
~~~

The health check returns `ok` even for an empty library. Open the same origin in a browser and enter the admin key stored in the local `.env`. Do not share rendered Compose configuration. It can expand secrets.

## Settings

| Variable | Default and effect |
| --- | --- |
| CT_BIND | `127.0.0.1`. For isolated LAN testing bind a single host interface |
| CT_PORT | 8080, available host TCP port |
| CT_ADMIN_KEY | Independently generated. Use 32–96 letters, digits, underscores or hyphens. Sign in again after rotation |
| CT_DEVICE_KEY | Same format, must differ from admin. Reflash after rotation |
| CT_MEDIA_GID | Current primary group on POSIX during setup, otherwise 10001. Container UID is 10001 |
| CT_MEDIA | Fixed at `/media` in Compose. The standalone JAR defaults to `media` in its working directory |

Setup preserves existing settings. Protect the host and backups. Container administrators can inspect environment variables. Use the same account for setup and import. Linux imports use mode 0640. Check group read and directory traversal permissions. Avoid world-writable directories.

After editing `.env` run `docker compose up -d --force-recreate --wait`. After importing use `docker compose restart server`. Both clear playback targets.

## Connect the speaker

Prefer a trusted HTTPS reverse proxy on the host. The following location assumes a TLS-enabled Nginx site with access restrictions. Do not log credentials or request bodies.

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

Preserve `ETag`, `Content-Length` and `Content-Range`. Avoid redirects and transcoding. Set a bare origin on the speaker. Check DNS, time synchronization and certificate trust. Keep the UI and API on the same origin.

For isolated LAN experiments bind `CT_BIND` to the server's test interface, restrict the firewall and recreate the container. Enable `ALLOW_HTTP` explicitly in firmware. HTTP exposes credentials and media in transit. Loopback on the board refers to the board itself.

## Local build

Use Java 25, Gradle Wrapper 9.7.1, Kotlin 2.4.21 and Spring Boot 4.2.0. Windows users can run `.\gradlew.bat test bootJar`. Set keys in your IDE or load only your own inspected setup file as below. The JAR does not load `.env` automatically.

~~~sh
./gradlew test bootJar
python3 -m unittest discover -s tests -p 'test_*.py' -v
set -a
. ./.env
set +a
java -jar build/libs/cleartone.jar --server.address=127.0.0.1
~~~

Stop containers using the same port first. Use Spring `--server.address` and `--server.port` for the standalone JAR. The console needs no Node build. The runtime container uses a read-only filesystem, read-only media and temporary memory storage.

## Maintenance

Stop playback and record the current commit and image ID. Back up private configuration, media and TLS settings outside Git. Update from a reviewed revision using `docker compose up -d --build --wait`. To roll back, check out the previous revision in a separate directory, restore private files and rebuild. Only one instance should manage a speaker. `docker compose down` leaves host files intact.

- Startup failure — inspect `docker compose logs --tail=100 server`. Verify two distinct keys and positive file sizes divisible by 120.
- Offline or 401 — check the credential role, bind, proxy headers, DNS, clock, certificate, Wi-Fi and serial sync status.
- Silent speaker — compare heartbeat age, generation, volume, local pause and buffer. The browser does not play media.
- Starvation — compare `bufferedMs`, `retries` and `underruns`. Verify range headers, length and unchanged media.
- Import trouble — check directory location, read permissions, regular files and hard-link support.
