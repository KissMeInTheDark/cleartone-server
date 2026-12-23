# Server measurements for 0.3.0

[简体中文](performance.md) · [Overview](../README.en.md) · [Script](../tests/benchmark.py)

Medians from three alternating pairs on one Windows x86-64 host. The 0.2.0 public Release JAR ran with default Corretto 25.0.4 settings. The 0.3.0 Windows program was built with Go 1.27.5. Both ran as standalone processes on ephemeral loopback ports with the same synthetic library and temporary keys.

| Metric | 0.2.0 | 0.3.0 |
| --- | ---: | ---: |
| Launch to first successful health request | 10.360 s | 0.203 s |
| Working set four seconds after health | 188.90 MiB | 10.44 MiB |
| Last working set sample under normal load | 185.30 MiB | 13.30 MiB |
| Largest sample during regular polling | 192.92 MiB | 13.30 MiB |
| Initial state response body | 121,195 B | 121,280 B |
| Unchanged catalog response body | 121,455.5 B | 526.5 B |
| Process CPU time for 2,000 extra consecutive polls | 3343.75 ms | 343.75 ms |
| Standalone app file | 25,950,488 B | 7,426,048 B |

Final working set decreased **92.8%** and recurring response bodies decreased **99.57%**. The first response still carries 1,000 titles and adds a version. Subsequent responses send tracks only on change. CPU measurements combine runtime, serialization, negotiation and response size effects. Regular Go CPU readings were close to clock granularity, so the table reports a separate burst.

## Reproduce

Verify both releases against their own SHA-256 files. In an isolated test environment with Java 25 and Python, run the following from source and adjust paths. Substitute the matching executable on Linux.

~~~sh
python -m pip install psutil==7.2.2
python tests/benchmark.py cleartone.jar cleartone-windows-amd64.exe --burst
~~~

Use `--java` with an absolute executable path and `--pairs` for 1–10 pairs (default 3). Each run prints JSON, followed by medians. Use a disposable environment.

- The fixture includes one 360,000-byte track and 999 unique single-packet files. No recordings, speakers or external traffic are involved.
- Fetch state, set gain to zero, select a track and verify every byte. Over 20 seconds send sync every 500 ms and request state every two seconds. Resume at byte 60,000 with the original ETag and verify the remaining bytes.
- Echo a version only with a complete local list. Response sizes exclude HTTP headers. Ten samples per run can yield fractional medians.
- Sample process RSS on each sync cycle. This can miss short spikes. After the regular workload, `--burst` sends 2,000 additional requests and measures the change in server user plus system CPU time, excluding the client.
- This short standalone test excludes Docker, browser, installed JRE size, FFmpeg conversion and wireless playback. It does not establish a safe container memory cap, device power use or audible latency.
