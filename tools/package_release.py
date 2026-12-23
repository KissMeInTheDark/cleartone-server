"""从同一份源码生成三个独立程序、带两种 Linux 架构的 Compose 部署包与校验清单。"""

import hashlib
import os
from pathlib import Path
import re
import shutil
import subprocess
from zipfile import ZIP_DEFLATED, ZipFile

ROOT = Path(__file__).resolve().parents[1]
TARGETS = (("linux", "amd64"), ("linux", "arm64"), ("windows", "amd64"))


def runtime_dockerfile(root):
    """与源码部署共用运行阶段。部署包只拷贝 BuildKit 选定的架构，不需要 Go。"""
    text = (root / "Dockerfile").read_text(encoding="utf-8")
    marker = "FROM ubuntu:24.04 AS runtime"
    binary = "COPY --from=build /out/cleartone-server"
    notice = "COPY --from=build /usr/local/go/LICENSE"
    if any(text.count(x) != 1 for x in (marker, binary, notice)):
        raise ValueError("Check Dockerfile stages before packaging")
    runtime = (marker + text.split(marker)[1]).replace(notice, "COPY GO-LICENSE.txt")
    runtime = runtime.replace(binary, "ARG TARGETARCH\nCOPY --chmod=755 bin/cleartone-linux-${TARGETARCH}")
    if "COPY --from" in runtime:
        raise ValueError("Deployment Dockerfile must be self-contained")
    return "# syntax=docker/dockerfile:1\n" + runtime


def release(root):
    """启用路径裁剪、关闭 VCS 元数据和 CGO，仅从明确列出的文件生成附件。"""
    version = (root / "VERSION").read_text(encoding="utf-8").strip()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise ValueError("VERSION must be a numeric major.minor.patch")
    out = root / "dist"
    out.mkdir(exist_ok=True)
    binaries = []
    for system, arch in TARGETS:
        path = out / f"cleartone-{system}-{arch}{'.exe' if system == 'windows' else ''}"
        env = dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch, GOFLAGS="", GOWORK="off",
                   GOAMD64="v1", GOARM64="v8.0")
        subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=",
                        "-o", str(path), "."], cwd=root, env=env, check=True)
        binaries.append(path)
    notice = out / "GO-LICENSE.txt"
    goroot = subprocess.check_output(["go", "env", "GOROOT"], cwd=root, text=True).strip()
    shutil.copyfile(Path(goroot) / "LICENSE", notice)
    archive = out / f"cleartone-server-{version}-compose.zip"
    with ZipFile(archive, "w", compression=ZIP_DEFLATED) as package:
        for binary in binaries:
            if binary.name.startswith("cleartone-linux-"):
                package.write(binary, "bin/" + binary.name)
        package.write(notice, notice.name)
        package.writestr("Dockerfile", runtime_dockerfile(root))
        package.writestr(".dockerignore", "**\n!bin/\n!bin/cleartone-linux-*\n!GO-LICENSE.txt\n"
                         "!tools/\n!tools/cleartone\n!tools/prepare.py\n!tools/scan.py\n")
        package.writestr("audio/", "")
        for item in ("VERSION", "compose.yaml", ".env.example", "LICENSE", "NOTICE.md", "tools/cleartone",
                     "tools/prepare.py", "tools/scan.py", "docs/import.md", "docs/import.en.md",
                     "docs/deploy.md", "docs/deploy.en.md"):
            package.write(root / item, item)
        for language in ("", ".en"):
            doc = (root / f"docs/deploy{language}.md").read_text(encoding="utf-8")
            package.writestr(f"README{language}.md", doc.replace("](deploy", "](docs/deploy")
                             .replace("](import", "](docs/import"))
    assets = [*binaries, notice, archive]
    hashes = "".join(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n" for path in assets)
    (out / "SHA256SUMS").write_bytes(hashes.encode("ascii"))
    print("Created", *(path.name for path in assets), "SHA256SUMS")


if __name__ == "__main__":
    release(ROOT)
