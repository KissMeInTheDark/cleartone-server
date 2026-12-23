# Deploy and maintain ClearTone

[简体中文](deploy.md) · [Supported media and import](import.en.md)

## 1. Install

Download `cleartone-server-VERSION-compose.zip` from **Releases**. It includes the tested executable JAR, Compose file, image recipe, tools and an empty `audio/` folder. GitHub's Source code downloads contain the development project. Compare the SHA-256 digest with `SHA256SUMS`.

The host needs Docker with Linux containers and Compose v2 supporting `up --wait`. The first build downloads the base image and packages. Java 25, Python, FFmpeg, libopus and the console are provided by the container. For air-gapped systems build the image on a connected host first.

Extract the folder and enter the directory containing `compose.yaml`. Configure an existing media location first if desired. Run the following. The second command displays private keys on your terminal.

~~~sh
docker compose up -d --build --wait
docker compose exec server cleartone keys
~~~

Open the [console](http://127.0.0.1:8080/) on the server host with `CT_ADMIN_KEY`. Put only the value of `CT_DEVICE_KEY` into the local firmware kit's `device.ini`. Empty libraries are supported. See section 3 to connect a phone or a speaker.

## 2. Read-only source

Use `audio/` next to `compose.yaml` or copy `.env.example` to `.env` and change the path. Use forward slashes with Windows Docker Desktop and allow sharing of the folder.

~~~text
audio/
├── Book/
│   ├── 001 Opening.m4a
│   └── 002 Chapter.mp3
└── Lectures/
    └── Part 1.flac
~~~

~~~dotenv
CT_AUDIO_DIR=/srv/audiobooks
# CT_AUDIO_DIR=E:/Audiobooks
~~~

- Startup automatically scans folders in the background after the service is ready. MP3, M4A, AAC, WAV, FLAC, OGG and Opus are supported within the [import constraints](import.en.md). Relative paths become sorted titles. Use zero-padded chapter numbers.
- `/source` is read-only. Converted tracks, the index and incremental cache go to `/data/tracks/`, `/data/library.tsv` and `/data/.scan-v1.json` on the named `library` volume. Generated keys live in `/data/credentials`. Protect this volume. Reserve about 21.6 MB per hour plus temporary files and historical outputs.
- Click **Rescan** in the console after adding or changing files, or run `docker compose exec server cleartone scan`. The summary appears in the initiating interface. The index is published at the end of a complete scan. No restart is needed.
- Recreate after changing a mount, port or key with `docker compose up -d --force-recreate --wait`. Unchanged files are reused. A service restart clears the playback target.
- An empty source protects the previous library. Only for an intentionally empty source, run `docker compose exec server cleartone scan --allow-empty`. Historical files are retained. There is no automatic garbage collection.

## 3. Connect

Use a trusted HTTPS reverse proxy in front of the loopback endpoint. Restrict access and keep authorization headers and bodies out of logs. In an existing TLS-enabled Nginx site, preserve length, ETag, ranges and original media bytes.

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

For an isolated test LAN, bind `CT_BIND` to one reachable server IPv4 address, limit firewall access, recreate and set `server_url` to the HTTP origin including the port. Set `allow_http=1` on the board. Loopback on the speaker only reaches itself. HTTP exposes keys and content. Never expose it publicly.

| Setting | Default and effect |
| --- | --- |
| CT_AUDIO_DIR | `./audio` on the host, read-only at `/source` |
| CT_BIND / CT_PORT | `127.0.0.1` / 8080 |
| CT_MEDIA_GID | 10001. The process runs as UID 10001. For group-restricted media set the group ID and allow read and directory traversal |
| CT_ADMIN_KEY / CT_DEVICE_KEY | Generated automatically if omitted. Override both together with distinct 32–96 character URL-safe strings. Removing overrides restores previously stored keys |

Recreate after changing settings and reflash device credentials after rotation. Avoid sharing expanded Compose output. Use `docker compose config --quiet` to validate.

## 4. Operations

Use `docker compose ps`, `docker compose logs --tail=100 server` and `docker compose down`. Avoid `down -v` because it removes keys, index and prepared media. Stop playback and back up the volume, local settings and sources before updates. Extract into a new directory, restore settings and keep the same project name (default `cleartone`), mount and volume. Run `docker compose up -d --build --wait`. For rollback restore a matching version and volume backup.

For startup errors check image access, ports, credentials and write permission on the data volume. For missing tracks check source access, storage and supported formats. For offline speakers check credentials, certificate trust, clock and network. For interruptions compare generation, elapsed time, retry and buffer counters with proxy response headers.

## 5. Standalone JAR

With Java 25 and a directory of prepared `.ct` tracks, set `CT_MEDIA` and the two distinct credential environment variables. Run `java -jar cleartone.jar --server.address=127.0.0.1`. The JAR includes the console. It does not automatically load `.env` or ship FFmpeg. Use the Compose package for automatic conversion.
