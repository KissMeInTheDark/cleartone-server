"""使用同一个已测试的 bootJar 制作 JAR、可直接部署的 Compose 包和 SHA-256 清单。"""

import hashlib
from pathlib import Path
import re
import shutil
from zipfile import ZIP_DEFLATED, ZipFile

ROOT = Path(__file__).resolve().parents[1]


def release(root: Path):
    """从白名单取文件。运行环境从源码 Dockerfile 的最终阶段生成，禁止打入音频和本地密钥。"""
    name = "cleartone.jar"
    jar = root / "build/libs" / name
    version = (root / "VERSION").read_text(encoding="utf-8").strip()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise ValueError("VERSION must be a numeric major.minor.patch")
    with ZipFile(jar) as app:
        if not {"BOOT-INF/classes/audio/cleartone/ApplicationKt.class",
                "BOOT-INF/classes/static/index.html"} <= set(app.namelist()):
            raise ValueError("Expected the complete executable JAR with embedded console")
        if f"Implementation-Version: {version}" not in app.read("META-INF/MANIFEST.MF").decode().splitlines():
            raise ValueError("JAR version does not match VERSION")
    text = (root / "Dockerfile").read_text(encoding="utf-8")
    marker = "FROM eclipse-temurin:25-jre-noble AS runtime"
    source = "COPY --from=build /work/build/libs/cleartone.jar"
    if text.count(marker) != 1 or text.count(source) != 2:
        raise ValueError("Check Dockerfile stages before packaging")
    runtime = marker + text.split(marker)[1].replace(source, "COPY cleartone.jar")
    if "COPY --from" in runtime:
        raise ValueError("Release Dockerfile cannot depend on build stages")
    out = root / "dist"
    out.mkdir(exist_ok=True)
    archive = out / f"cleartone-server-{version}-compose.zip"
    shutil.copyfile(jar, out / name)
    with ZipFile(archive, "w", compression=ZIP_DEFLATED) as package:
        package.write(jar, name)
        package.writestr("Dockerfile", "# syntax=docker/dockerfile:1\n" + runtime)
        package.writestr(".dockerignore", "**\n!cleartone.jar\n!tools/\n!tools/cleartone\n!tools/prepare.py\n!tools/scan.py\n")
        package.writestr("audio/", "")
        for item in ("VERSION", "compose.yaml", ".env.example", "LICENSE", "NOTICE.md", "tools/cleartone",
                     "tools/prepare.py", "tools/scan.py", "docs/import.md", "docs/import.en.md",
                     "docs/deploy.md", "docs/deploy.en.md"):
            package.write(root / item, item)
        for language in ("", ".en"):
            doc = (root / f"docs/deploy{language}.md").read_text(encoding="utf-8")
            package.writestr(f"README{language}.md", doc.replace("](deploy", "](docs/deploy")
                             .replace("](import", "](docs/import"))
    hashes = "".join(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n"
                     for path in (out / name, archive))
    (out / "SHA256SUMS").write_bytes(hashes.encode("ascii"))
    print(f"Created {archive.name}, {name}, SHA256SUMS")


if __name__ == "__main__":
    release(ROOT)
