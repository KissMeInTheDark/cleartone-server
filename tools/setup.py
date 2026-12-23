"""在服务端项目根目录创建仅本机使用的随机密钥和媒体目录。"""

import os
from pathlib import Path
import secrets


def main():
    """独占创建，不覆盖已有密钥，终端和流水线均不输出秘密。"""
    root = Path(__file__).resolve().parents[1]
    (root / "media").mkdir(mode=0o750, exist_ok=True)
    try:
        fd = os.open(root / ".env", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    except FileExistsError:
        print(".env 已存在，配置保持不变 / existing configuration preserved")
        return
    with os.fdopen(fd, "w", encoding="ascii", newline="\n") as out:
        out.write("CT_BIND=127.0.0.1\nCT_PORT=8080\n")
        if os.name == "posix":
            out.write(f"CT_MEDIA_GID={os.getgid()}\n")
        for role in ("ADMIN", "DEVICE"):
            out.write(f"CT_{role}_KEY={secrets.token_urlsafe(32)}\n")
    print("已在本地创建 .env 和 media/，请勿分享密钥 / keep .env private")


if __name__ == "__main__":
    main()
