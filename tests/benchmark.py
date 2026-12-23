"""仅测本地隔离进程。基线 JAR、Go 可执行文件和 psutil 均由测试者提供。"""

import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import statistics
import subprocess
import tempfile
import time

import psutil


def fixture(root):
    """创建 1000 条有效目录项，第一条是 60 秒的等长测试包，不含真实音频。"""
    media = root / "tracks"
    media.mkdir()
    rows = []
    payload = bytes(range(120)) * 3000
    for i in range(1000):
        data = i.to_bytes(4, "little") * 30 if i else payload
        digest = hashlib.sha256(data).hexdigest()
        (media / (digest + ".ct")).write_bytes(data)
        rows.append(f"{digest}\tBook {1 + i // 100:03d}/Chapter {1 + i % 100:03d}\n")
    (root / "library.tsv").write_bytes("".join(rows).encode())
    return payload


def measure(root, payload, name, command, burst):
    """两种进程均从回环随机端口启动，凭据按次生成。"""
    admin, device = secrets.token_urlsafe(32), secrets.token_urlsafe(32)
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("CT_", "SPRING_", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "JAVA_TOOL_OPTIONS",
                                "GOMEMLIMIT", "GOGC", "GOMAXPROCS"))}
    env.update(CT_BIND="127.0.0.1", CT_PORT="0", CT_MEDIA=str(root / "tracks"),
               CT_INDEX=str(root / "library.tsv"), CT_ADMIN_KEY=admin, CT_DEVICE_KEY=device)
    start = time.monotonic()
    server = subprocess.Popen(command, cwd=root, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT,
                              creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    try:
        proc = psutil.Process(server.pid)
        while server.poll() is None and time.monotonic() - start < 60:
            port = next((c.laddr.port for c in proc.net_connections(kind="tcp4")
                         if c.status == "LISTEN" and c.laddr.ip == "127.0.0.1"), None)
            if port:
                break
            time.sleep(0.02)
        else:
            raise RuntimeError(f"{name} failed to start")
        client = http.client.HTTPConnection("127.0.0.1", port, timeout=15)
        try:
            return exercise(proc, client, payload, name, start, admin, device, burst)
        finally:
            client.close()
    finally:
        if server.poll() is None:
            server.terminate()
        try:
            server.wait(timeout=10)
        except subprocess.TimeoutExpired:
            server.kill()
            server.wait()


def exercise(proc, client, payload, name, start, admin, device, burst):
    """固定时间驱动一次完整下载、一次续传和同频率的控制与轮询。"""
    def request(path, key=None, form=None, **headers):
        if key:
            headers["Authorization"] = "Bearer " + key
        if form:
            headers["Content-Type"] = "application/x-www-form-urlencoded"
        client.request("POST" if form else "GET", path, body=form, headers=headers)
        response = client.getresponse()
        body = response.read()
        assert response.status == (206 if "Range" in headers else 200), (path, response.status)
        return body

    health = request("/health")
    assert health == b"ok"
    ready = time.monotonic() - start
    time.sleep(4)
    idle = proc.memory_info().rss
    cpu = sum(proc.cpu_times()[:2])
    initial = request("/api/state", admin)
    state = json.loads(initial)
    track = hashlib.sha256(payload).hexdigest()
    assert len(state["tracks"]) == 1000 and state["tracks"][0]["id"] == track
    header = {"X-ClearTone-Catalog": state["catalogVersion"]} if name == "go" else {}
    request("/api/control", admin, "action=volume&value=0", **header)
    gen = json.loads(request("/api/control", admin, "action=play&track=" + track, **header))["generation"]
    media = "/api/media/" + track
    full = request(media, device)
    assert full == payload
    sizes, rss = [], []
    begin = time.monotonic()
    for i in range(40):
        form = (f"generation={gen}&state=playing&error=none&bufferedMs={60000-i*500}&playedMs={i*500}"
                "&retries=0&underruns=0&mic1=0&mic2=0&ref=0&clean=0&clips=0&wakes=0&listening=0&volume=0")
        reply = request("/api/sync", device, form).decode().split()
        assert len(reply) == 6 and reply[:3] == [str(gen), "1", "0"] and reply[-1] == track
        if i % 4 == 0:
            body = request("/api/state", admin, **header)
            current = json.loads(body)
            assert current["online"] and current["selected"] == track
            assert ("tracks" not in current) if header else len(current["tracks"]) == 1000
            sizes.append(len(body))
        if i == 20:
            part = request(media, device, Range="bytes=60000-", **{"If-Range": f'"{track}"'})
            assert part == payload[60000:]
        rss.append(proc.memory_info().rss)
        time.sleep(max(0, begin + (i+1)*0.5 - time.monotonic()))
    result = dict(ready_ms=round(1000*ready), idle_MiB=round(idle/1048576, 2),
                  last_MiB=round(rss[-1]/1048576, 2), sample_max_MiB=round(max(rss)/1048576, 2),
                  load_cpu_ms=round(1000*(sum(proc.cpu_times()[:2])-cpu), 2),
                  initial_bytes=len(initial), poll_bytes=statistics.median(sizes))
    if burst:
        # 低频负载可能小于系统 CPU 计时粒度，单列密集轮询，不混入上面的工作集。
        cpu = sum(proc.cpu_times()[:2])
        for _ in range(2000):
            body = request("/api/state", admin, **header)
            assert (b'"tracks":' in body) == (not header)
        result["burst_cpu_ms"] = round(1000*(sum(proc.cpu_times()[:2])-cpu), 2)
    return result


def main():
    """交替顺序重复，逐轮输出 JSON，最后一行是每项中位数。"""
    parser = argparse.ArgumentParser()
    parser.add_argument("jar", type=Path)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--java", default="java")
    parser.add_argument("--burst", action="store_true", help="额外连续请求 2000 次管理状态")
    parser.add_argument("--pairs", type=int, choices=range(1, 11), default=3)
    args = parser.parse_args()
    if not __debug__:
        raise SystemExit("Run without -O to enable response validation")
    commands = {"java": [args.java, "-jar", str(args.jar.resolve(strict=True)),
                         "--server.address=127.0.0.1", "--server.port=0"],
                "go": [str(args.binary.resolve(strict=True))]}
    results = {key: [] for key in commands}
    with tempfile.TemporaryDirectory(prefix="ct-bench-") as directory:
        root = Path(directory)
        payload = fixture(root)
        for i in range(args.pairs):
            for name in (commands if i % 2 == 0 else reversed(commands)):
                values = measure(root, payload, name, commands[name], args.burst)
                results[name].append(values)
                print(json.dumps({"run": i+1, name: values}), flush=True)
    print(json.dumps({name: {k: statistics.median(row[k] for row in rows) for k in rows[0]}
                      for name, rows in results.items()}))


if __name__ == "__main__":
    main()
