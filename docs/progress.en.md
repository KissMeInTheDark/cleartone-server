# Development status

[简体中文](progress.md) · [Overview](../README.en.md)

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

Run M1–M4, P1–P4 and L1 from the companion firmware's `docs/progress.md`. Record matching commits, generation, queued duration, retry and underrun changes, wake count and physical onset time. Check packet boundaries after deliberate outages. A stop reaches the speaker on the next successful sync. Offline devices cannot be stopped immediately.

No stability, distance or echo attenuation claims are made without hardware measurements. This stage has no model calls, semantic commands, persistent bookmarks or OTA.
