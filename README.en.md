# ClearTone Server

[简体中文](README.md) · English · [Deployment](docs/deploy.en.md) · [Import](docs/import.en.md) · [Protocol](docs/protocol.en.md) · [Progress](docs/progress.en.md)

A self-hosted audio library, resumable stream and responsive console for one screen-free speaker. The companion repository is `cleartone-firmware` under the same GitHub account. Phase 1 focuses on microphone capture, acoustic echo cancellation, wake during playback and uninterrupted listening.

## v0.4.0 · Faster playback controls

With v0.4.0 firmware, the speaker can wait for updates during sync. When you select a track, pause, resume, stop or change volume, the server immediately sends the latest target to the waiting speaker. The 60-second prefetch limit and microphone processing are unchanged.

In a silent test on one board with 50 starts per build, median time from sending a command to reading the first I²S write log on the host fell from 648.5 ms to 360 ms. The comparison used v0.3.0 and local candidate builds that still reported 0.3.0 on both ends. Audible onset and on-board performance of the v0.4.0 release assets remain unverified. See [timing, resource use and test limits](docs/progress.en.md).

## Why build it?

A brief Wi-Fi outage, a false wake or a late response to a previous selection can interrupt an audiobook. ClearTone exposes the speaker's playback position, remaining buffer, wake events and retry counters next to the requested controls. A working button alone cannot establish that a speaker played anything.

The device processes sound and wake words locally. The server delivers media and control targets. Buffered audio can continue through short control outages. There is no raw microphone upload, runtime LLM, speech service or database.

## Quick start

Only Docker with Linux containers and Compose v2 are required. In **Releases → v0.4.0**, download `cleartone-server-0.4.0-compose.zip` and `SHA256SUMS`. [Verify the ZIP](docs/build.en.md) before extracting it. The package includes Linux amd64 and arm64 programs and a runtime image recipe. Initial startup downloads the base image and packages. No host installation of Go, Python or FFmpeg is necessary.

**Upgrading from 0.2.0 or 0.3.0?** Follow [upgrade and rollback](docs/deploy.en.md) to back up first. Keep the Compose project name, volume, keys and audio directory. You can update the server first. Older firmware keeps polling. Both ends need the update to wait for commands. If using a reverse proxy, forward the optional `X-ClearTone-Wait` header and allow enough read time for a 500 ms wait plus network overhead on `POST /api/sync`.

Run these commands in the extracted directory. The second prints private keys on your terminal.

~~~sh
docker compose up -d --build --wait
docker compose exec server cleartone keys
~~~

1. On the host open the [console](http://127.0.0.1:8080/) with `CT_ADMIN_KEY`. Keys persist in a Docker volume.
2. Put local files in `audio/` and select **Rescan**. Alternatively set `CT_AUDIO_DIR` in `.env` before startup to use an existing read-only library. Automatic startup scanning stores results in a separate named volume. See [directory examples](docs/import.en.md).
3. The default bind is loopback. Follow the [network guide](docs/deploy.en.md), then put the origin and only `CT_DEVICE_KEY` in your local firmware kit's `device.ini`. Flash and confirm reported playback.

[Build your own assets](docs/build.en.md) from a fork with Actions or a source ZIP with Docker Buildx. Releases also provide standalone Linux amd64, Linux arm64 and Windows amd64 binaries with an embedded console for prepared tracks.

## Management

The console fetches the full catalog at login and when tracks, titles or order change. Regular polls and playback selection reuse existing rows. The console supports Chinese and English, keyboard controls, narrow screens and dark mode. The key lives only in page memory. Reloading requires signing in again. Playback happens on the device.

![Desktop console with simulated telemetry](docs/desktop.png)

[Mobile layout](docs/mobile.png) · Both screenshots use a running server with a test track and simulated device reports.

| Area | Phase 1 |
| --- | --- |
| Library | Read-only `/source`, automatic import on startup, on-demand rescan and persistent results in `/data` |
| Playback | Select, replay, pause, resume, stop, volume. Mono 24 kHz Opus, 48 kbit/s, fixed 20 ms packets with boundary-checked resume |
| Diagnostics | Microphones, reference and processed levels, clipping, wakes, buffer, position, retries, underruns and errors. Only the last report is kept in memory |
| Hardware | Waveshare ESP32-S3-AUDIO-Board v1.1 N16R8 with ES7210 and ES8311, using the companion firmware. Other hardware and production stability remain unverified |
| Out of scope | LLM, ASR, TTS, semantic actions, music search, cloud storage, persistent bookmarks, automatic chapter queues, provisioning app, OTA, multiple speakers and multi-user accounts |

A server restart clears the target and instructs the speaker to stop. Network resilience depends on the actual queued duration. See the [contract and failure modes](docs/protocol.en.md).

## Engineering

The Go standard library serves embedded HTML/CSS/JS. Compose runs one container with Python and FFmpeg for on-demand import. In the 0.3.0 standalone 1,000-track test, the final working set was 13.3 MiB. See [measurements and reproduction](docs/performance.en.md). CI covers real HTTP tests, import, image build, container health and browser controls.

[Build and deployment](docs/deploy.en.md) · [Progress and evidence](docs/progress.en.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Third-party software](NOTICE.md)

OpenAI Codex (GPT-6) coordinated development, implemented the service, integrated components and prepared tests and documentation. GPT-6.3 Astra (high) assisted with web, media and device modules. These development models are not required at runtime. Original code uses [0BSD](LICENSE).
