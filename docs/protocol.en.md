# Single-speaker HTTP protocol

[简体中文](protocol.md) · [Deployment](deploy.en.md)

The console and service share an origin. Static console files and `GET /health` are public. Other requests use `Authorization: Bearer <role key>`. Never place keys in URLs. POST bodies are `application/x-www-form-urlencoded`. There is no registration, microphone upload, file upload or URL proxy endpoint.

## Administration

`GET /api/state` and successful `POST /api/control` return a JSON snapshot. Its `catalogVersion` is a 64-character lowercase hex digest of ordered track IDs, durations and titles. Omit the header on first use and after signing in again. Send `X-ClearTone-Catalog: <cached version>` to either endpoint when a complete list is available.

On a match, keep the local list and update device, scan and playback state. The response omits `tracks`. Missing or mismatched versions return all tracks, including `[]` to clear the list. This version is independent of the audio `ETag` and device sync. POST form bodies allow up to 4096 bytes. Duplicate fields return 400, oversized requests 413, and invalid content types 415.

| Field | Meaning |
| --- | --- |
| tracks | Array of id (64 lowercase SHA-256 hex digits of the packet file), title and durationMs |
| selected, playing, volume | Desired track ID (empty when stopped), playback flag and gain |
| generation | Changes on play, replay and stop. Pause, resume and volume preserve it |
| ageMs, online | Milliseconds since a report, −1 before the first. A report within five seconds means online |
| device | Last report or null. A mismatched generation can describe an older track |

`POST /api/control` takes one action per form. `action=play` requires `track` and starts a new generation from the beginning, even for the same ID. `pause` and `resume` preserve position, returning 409 without a selection. `stop` clears the target. `volume` requires an integer `value` in 0–60, initially 5. Zero mutes.

`action=scan` starts a container-only background rescan. Duplicate requests are coalesced. Standalone mode returns 409. Snapshot `scan` contains state (disabled, pending, running, done, protected or error), imported, reused, failed and retained counts.

Success acknowledges the target. Only the latest offline target survives. Check state after a timeout before repeating play. At EOF the device reports `ended`. Use play to replay. Local buttons affect device state independently.

## Device

`POST /api/sync` runs about every 500 ms with up to four seconds of backoff. The media connection is independent. Required fields are listed below.

Devices may send `X-ClearTone-Wait: <generation> <transportRevision> <volumeRevision>` using the last applied target. Use decimal integers separated by single spaces. Omit the header on the first sync. The server records the report and arrival time immediately. A single header matching all three current values allows the request to wait up to 500 ms. Stale, missing or repeated headers get the current target immediately.

A successful play, stop, pause, resume or volume command wakes pending requests. The response uses the latest target after notification or timeout, so several changes can coalesce. Disconnecting cancels the wait. Heartbeat age starts at request arrival. The form and six-field response are unchanged for older devices.

| Form fields | Values |
| --- | --- |
| generation, state, error | Applied generation, initially 0. One of idle, buffering, playing, paused, ended, error. Error identifier or none |
| bufferedMs, playedMs | Buffered duration 0–60000 and time submitted to the output, in milliseconds |
| retries, underruns | Current media retry and starvation counters |
| mic1, mic2, ref, clean | Latest peak levels for the microphones, reference and processed output, 0–32768. These samples cannot establish echo attenuation |
| clips, wakes | Clipped input samples and verified wakes since boot |
| listening, volume | Local wake window 0 or 1, actual volume 0–60 |

The reply is one ASCII line without a trailing newline. Fields use single spaces.

~~~text
generation play volume transportRevision volumeRevision id
~~~

`play` is 0 or 1. An empty track is `-`. Polls run serially. Separate transport and gain revisions prevent repeated snapshots from overwriting local button actions. Device restart reapplies the target and may restart a track. Server restart creates a new generation and stops playback.

## Media

`GET /api/media/{id}` returns 200, `Content-Length`, `ETag: "{id}"` and contiguous 120-byte mono Opus packets. Each represents 20 ms, decoded at 24 kHz. One hour uses about 21.6 MB.

Multiply complete queued packets by 120 to get N. Discard the last partial packet. Send `Range: bytes=N-` and the original ETag in `If-Range`. Accept only 206, matching ETag, exact `Content-Range` and the correct remaining length.

400 indicates invalid input, 401 wrong role or credentials, 404 unknown resource, 409 changed media or missing selection, 412 missing or stale validator, 416 invalid range. Firmware retries 408, 425, 429, 5xx and transient transport failures.

The scanner computes content digests and publishes an atomic index. The running server reloads changed indexes. Keep prepared files immutable. Reads check identity, time and size. Standalone mode indexes prepared tracks at startup.
