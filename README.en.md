# ClearTone Server

[简体中文](README.md) · English · [Deployment](docs/deploy.en.md) · [Import](docs/import.en.md) · [Protocol](docs/protocol.en.md) · [Progress](docs/progress.en.md)

A self-hosted audio library, resumable stream and responsive console for one screen-free speaker. The companion repository is `cleartone-firmware` under the same GitHub account. Phase 1 focuses on microphone capture, acoustic echo cancellation, wake during playback and uninterrupted listening.

## Why build it?

A brief Wi-Fi outage, a false wake or a late response to a previous selection can interrupt an audiobook. ClearTone exposes the speaker's playback position, remaining buffer, wake events and retry counters next to the requested controls. A working button alone cannot establish that a speaker played anything.

The device processes sound and wake words locally. The server delivers media and control targets. Buffered audio can continue through short control outages. There is no raw microphone upload, runtime LLM, speech service or database.

## Quick start

Install Docker Engine, Docker Compose v2 and Python 3.10+. From the repository root run the commands below. Use `python3` on systems that require it.

~~~sh
python tools/setup.py
docker compose up -d --build --wait
docker compose ps
~~~

1. Open the [local console](http://127.0.0.1:8080/) with `CT_ADMIN_KEY` from the new local `.env` file. Setup does not print or replace credentials. The server binds to loopback by default.
2. Install FFmpeg with libopus. For a local file you are authorized to use, run `python tools/prepare.py "chapter.wav" --title "Chapter 1"` then `docker compose restart server` to refresh the library. An empty library is valid. See [import](docs/import.en.md).
3. Configure a reachable HTTPS origin per the [deployment guide](docs/deploy.en.md), or opt into HTTP on an isolated test LAN. Set the origin, Wi-Fi and only `CT_DEVICE_KEY` in the firmware menu and flash the board. Select a track, then check the reported generation, online state and progress.

## Management

The built-in console supports Chinese and English, keyboard controls, narrow screens and dark mode. The key lives only in page memory. Reloading requires signing in again. Playback happens on the device.

![Desktop console with simulated telemetry](docs/desktop.png)

[Mobile layout](docs/mobile.png) · Both screenshots use a running server with a test track and simulated device reports.

| Area | Phase 1 |
| --- | --- |
| Library | Read-only `media/`, indexed at startup by content. Local import tool, no web uploads |
| Playback | Select, replay, pause, resume, stop, volume. Mono 24 kHz Opus, 48 kbit/s, fixed 20 ms packets with boundary-checked resume |
| Diagnostics | Microphones, reference and processed levels, clipping, wakes, buffer, position, retries, underruns and errors. Only the last report is kept in memory |
| Hardware | Waveshare ESP32-S3-AUDIO-Board v1.1 N16R8 with ES7210 and ES8311, using the companion firmware. Hardware acceptance is pending |
| Out of scope | LLM, ASR, TTS, semantic actions, music search, cloud storage, persistent bookmarks, automatic chapter queues, provisioning app, OTA, multiple speakers and multi-user accounts |

A server restart clears the target and instructs the speaker to stop. Network resilience depends on the actual queued duration. See the [contract and failure modes](docs/protocol.en.md).

## Engineering

Kotlin, Spring Boot 4, Java 25, Gradle Wrapper and native HTML/CSS/JS build into a single executable JAR. Compose runs one container. Public dependencies only. CI covers real HTTP tests, import, image build, container health and browser controls.

[Build and deployment](docs/deploy.en.md) · [Progress and evidence](docs/progress.en.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Third-party software](NOTICE.md)

OpenAI Codex (GPT-6) coordinated development, implemented the service, integrated components and prepared tests and documentation. GPT-6.3 Astra (high) assisted with web, media and device modules. These development models are not required at runtime. Original code uses [0BSD](LICENSE).
