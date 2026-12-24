# Development status

[简体中文](progress.md) · [Overview](../README.en.md)

## v0.4.0 · Waiting for commands during device sync

**Median time from sending a play command to reading the first I²S write log on the host fell by 44.5%. P95 fell by 42.9%.** Faster command delivery accounted for most of the gain. The baseline used the official v0.3.0 release. The local candidate included the pause fix and still reported 0.3.0 on both server and firmware. These results cover that comparison only. The v0.4.0 release assets have yet to be tested on the board.

### Compatibility and deployment

`POST /api/sync` keeps all 15 form fields and the six-field response. The server records the heartbeat first. It waits up to 500 ms only when a single `X-ClearTone-Wait` header exactly matches the current generation, transport revision and volume revision. Successful playback and volume commands immediately wake all waiting requests to return the latest target. Older firmware and requests with stale, malformed or duplicate headers get the target immediately. Forward the header through reverse proxies and allow read time for the wait plus network overhead. See the [protocol](protocol.en.md) and [upgrade guide](deploy.en.md).

In an isolated loopback test, a request without the header took 5.2 ms. An unchanged matching target took 500.7 ms. All 12 control changes woke requests early. Candidate firmware connected to the old server averaged 494 ms between idle heartbeats. Go tests, race detection and `go vet` passed. Windows permissions prevented the existing library symlink test from running.

### Silent playback on one board

One Waveshare ESP32-S3-AUDIO-Board v1.1 N16R8 connected over the LAN directly to a standalone Go process on the same Windows host for both runs. Both used three identical silent Opus tracks at zero volume and output gain. Each run included 50 starts, matched to logs by generation. Host timing includes the management request, network, firmware scheduling and serial transfer. Device timing starts at track selection. Each row uses its own distribution. P95 is the 48th ordered sample. Percentiles cannot be added.

| Stage (ms) | v0.3.0 median | Candidate median | v0.3.0 P95 | Candidate P95 |
| --- | ---: | ---: | ---: | ---: |
| Command to host reading the selection log | 281.5 | 46.5 | 547 | 157 |
| Device selection to first packet queued | 55 | 55 | 88 | 141 |
| Device selection to first I²S write | 315.5 | 320.5 | 336 | 425 |
| Command to host reading the first write log | 648.5 | 360 | 875 | 500 |

The host read the first write log within 500 ms in 15/50 baseline starts and 49/50 candidate starts. Median command delivery time fell by 83.5%. After selection, P95 increased for both first packet and first write. The runs were sequential, with uncontrolled wireless interference and host load. The candidate build also overlapped part of the baseline run. The cause of the variation remains uncertain.

### Stability and resources

Separate control runs used 15 starts per build. They covered switching and pausing during prefetch, pausing with a full buffer, resuming, stopping, replaying, playing through two buffer cycles and reaching the natural end of a 90-second track. Both builds kept the 60-second prefetch limit, 2-second startup and 5-second recovery thresholds, and microphone processing. After 30 seconds of continuous playback, both queues held 59.96–59.98 seconds. Neither run showed a restart, underrun, retry, dropped capture, lost DMA block, clip or confirmed wake.

| Metric | v0.3.0 | Candidate |
| --- | ---: | ---: |
| Sampling duration (s) | 310.2 | 295.8 |
| Go process samples | 256 | 239 |
| Go mean CPU use (one logical core) | 0.369% | 0.218% |
| Go mean / peak working set (MiB) | 15.40 / 15.74 | 15.54 / 16.39 |
| Go median handle count | 181 | 186 |
| Device core 0 / 1 mean utilization | 80.45% / 62.29% | 81.27% / 63.69% |
| Minimum sampled free internal heap (KiB) | 82.57 | 82.50 |
| Minimum sampled free PSRAM (MiB) | 6.696 | 6.696 |
| Batches sent to the audio front end per second | 15.624 | 15.626 |
| Console report age P95 / maximum (ms) | 583 / 783 | 587 / 1788 |

Go figures include console polling. Working set measures resident process memory. One run per build cannot establish significance. Candidate report age exceeded one second twice, staying below the five-second offline threshold. The cause remains unknown. The earlier [0.3.0 test with 1,000 tracks](performance.en.md) used a different workload.

An earlier candidate advanced 20 ms after the first pause report and was rolled back. Firmware now confirms pause after submitting the last frame. Only the corrected candidate appears in the tables. In 20 additional pause and resume cycles, the position held from the first pause report across at least two heartbeats and advanced again on resume every time.

This comparison covers digital output only. It did not measure audible onset, listening quality, human wake trials, network recovery, eight-hour playback, containers, transcoding or large catalogs.

## Previous versions and verification scope

**0.3.0 · Go server and versioned catalog**　The embedded console preserves the 0.2.0 device contract, resume behavior and volume layout. Chrome exercised the live Windows service. A separate 5,000-track simulation checked DOM reuse. See the [1,000-track comparison](performance.en.md). Consult the matching workflow for container and race checks. Firmware is unchanged.

**0.2.0 · Delivery and indexing**　Linux CI verified a deployment from the ZIP alone. The container generates persistent credentials and supports startup and web rescans. A silent WAV fixture exercised FFmpeg, read-only input, packet lengths, duration and digest. Container recreation reused the cached track and both keys. Import tests cover missing, corrupt, duplicate and linked inputs. See [build and release](build.en.md).

**0.1.0-dev · Phase 1**　Build, container startup and browser management have baseline verification. Hardware integration and listening tests remain open. Refer to Actions for each revision.

| Area | Evidence | Boundary |
| --- | --- | --- |
| Build | Go tests, three target binaries, source and ZIP Compose health checks on Linux CI | No production deployment |
| Media | Import and rescan tests cover split pages, invalid streams, limits, paths, existing titles and process failures | No audiobook encoding, decode or acoustic comparison |
| Protocol | Real loopback HTTP tests cover roles, full-packet resume, invalid ranges, commands and late reports. Thirty mid-packet response closes and complete-packet resumes recovered all 3,072,000 fixture bytes in order | Device reports are simulated |
| Console | Desktop Chrome against the live Go service covers credentials, controls, keyboard gain and logout. Mobile simulation covers offline, errors, long names and language. CI uses Chromium against Compose | No physical phone or screen reader testing |
| Integration | Commands, simulated reports and live dashboard exercised together | Real acoustics, long playback, outages and switching remain open |

## Next hardware checks

Run M1–M4, P1–P4 and L1 from the companion firmware's `docs/progress.md`. Record matching commits, generation, queued duration, retry and underrun changes, wake count and physical onset time. Check packet boundaries after deliberate outages. A stop reaches the speaker on the next successful sync. Offline devices cannot be stopped immediately.

No stability, distance or echo attenuation claims are made without hardware measurements. This stage has no model calls, semantic commands, persistent bookmarks or OTA.
