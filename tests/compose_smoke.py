"""仅在 CI 的空白临时部署目录中检查真实容器、静音 PCM 格式输入和持久卷。"""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import time
from urllib.request import Request, urlopen
import wave


def compose(*args):
    """避免将容器中的私有配置复制到日志。"""
    return subprocess.check_output(["docker", "compose", *args], timeout=150)


def keys():
    """只把本轮临时凭据交给回环端口。"""
    output = compose("exec", "-T", "server", "cleartone", "keys").decode()
    values = dict(row.split("=", 1) for row in output.splitlines())
    assert len(values["CT_ADMIN_KEY"]) >= 32 and values["CT_ADMIN_KEY"] != values["CT_DEVICE_KEY"]
    return values


def request(key, path, form=None, version=None):
    """访问已启动的临时进程。"""
    req = Request("http://127.0.0.1:8080/api/" + path, data=form, headers={"Authorization": "Bearer " + key})
    if version:
        req.add_header("X-ClearTone-Catalog", version)
    return urlopen(req, timeout=5).read()


def settled(admin):
    """等待后台转换结束，不用固定延时推断是否成功。"""
    for _ in range(120):
        status = json.loads(request(admin, "state"))
        if status["scan"]["state"] not in {"pending", "running"}:
            return status
        time.sleep(.25)
    raise RuntimeError("scan timed out")


def main():
    """在临时测试项目验证空目录、增量扫描、只读挂载和重启复用。"""
    if os.environ.get("GITHUB_ACTIONS") != "true":
        raise SystemExit("For disposable CI installations only")
    os.chdir(sys.argv[1])
    source = Path("audio")
    assert not list(source.iterdir())
    identity = keys()
    admin = identity["CT_ADMIN_KEY"]
    empty = settled(admin)
    assert not empty["tracks"]
    assert "tracks" not in json.loads(request(admin, "state", version=empty["catalogVersion"]))
    # 静音零样本仅验证输入格式和转码，无用户媒体或设备参与。
    folder = source / "卷一"
    folder.mkdir()
    original = folder / "第一章.wav"
    with wave.open(str(original), "wb") as out:
        out.setparams((1, 2, 16000, 0, "NONE", ""))
        out.writeframes(bytes(32000))
    initial = original.read_bytes()
    request(admin, "control", b"action=scan")
    result = settled(admin)
    assert result["scan"]["imported"] == 1, result["scan"]
    version = result["catalogVersion"]
    assert version != empty["catalogVersion"]
    assert json.loads(request(admin, "state", version=empty["catalogVersion"]))["tracks"] == result["tracks"]
    assert "tracks" not in json.loads(request(admin, "state", version=version))
    track, = result["tracks"]
    assert track["title"] == "卷一/第一章"
    body = request(identity["CT_DEVICE_KEY"], "media/" + track["id"])
    assert len(body) % 120 == 0 and len(body) >= 6000 and hashlib.sha256(body).hexdigest() == track["id"]
    compose("exec", "-T", "server", "sh", "-ec",
            "test -s /data/library.tsv && test -s /data/.scan-v1.json && "
            "grep -q ' /source ro[, ]' /proc/self/mountinfo")
    compose("up", "-d", "--force-recreate", "--wait", "--wait-timeout", "100")
    assert identity == keys()
    reloaded = settled(admin)
    assert reloaded["tracks"] == [track] and reloaded["scan"]["reused"] == 1
    assert reloaded["catalogVersion"] == version
    assert "tracks" not in json.loads(request(admin, "control", b"action=volume&value=0", version))
    assert original.read_bytes() == initial and set(source.rglob("*")) == {folder, original}
    print("Read-only input, FFmpeg, web rescan, range-ready media and persistent keys verified")


if __name__ == "__main__":
    main()
