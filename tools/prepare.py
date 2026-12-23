"""从单个本地媒体文件导入固定长度 Opus 包。"""

import argparse
import logging
import os
from pathlib import Path
import re
import subprocess
import tempfile
from typing import BinaryIO, Iterator
import unicodedata


MAX_BYTES = 2_147_483_647
PACKET_BYTES = 120

# 仅传入父进程已打开的输入，禁止列表解封装器和外部协议。
COMMAND = [
    "ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-xerror",
    "-protocol_whitelist", "pipe", "-format_whitelist", "wav,mp3,flac,ogg,aac,mov,mp4,m4a,3gp,3g2,mj2",
    "-i", "pipe:0", "-map", "0:a:0", "-map_metadata", "-1", "-map_chapters", "-1",
    "-ac", "1", "-ar", "24000", "-c:a", "libopus", "-b:a", "48000",
    "-vbr", "off", "-frame_duration", "20", "-f", "ogg", "pipe:1",
]


def local_file(value: str) -> Path:
    """在访问文件前过滤 URL、UNC 路径与命名管道。"""
    path = Path(value)
    if value.startswith(("//", "\\")) or ":" in value[len(path.drive):]:
        raise ValueError("Only local file paths are accepted")
    if os.name == "nt":
        from ctypes import windll

        # 拒绝映射网络盘及 UNC 共享，检查发生在打开输入之前。
        anchor = path.absolute().anchor
        if anchor.startswith("\\") or windll.kernel32.GetDriveTypeW(anchor) == 4:
            raise ValueError("Network shares are not accepted")
    path = path.resolve(strict=True)
    if path.drive.startswith("\\") or not path.is_file():
        raise ValueError("Expected a regular local file")
    return path


def filename(title: str) -> str:
    """标题只允许一个可移植文件名，不隐式修剪或替换字符。"""
    if (not title or title != title.strip() or title.startswith(".") or title.endswith(".")
            or len(title.encode("utf-8")) > 180
            or re.fullmatch(r"CON|AUX|NUL|PRN|CONIN\$|CONOUT\$|(?:COM|LPT)[1-9¹²³]",
                            title.split(".", 1)[0].rstrip().upper())
            or any(c in '<>:"/\\|?*' or unicodedata.category(c) in {"Cc", "Cf"} for c in title)):
        raise ValueError("Invalid title. Use a plain name of 1 to 180 UTF-8 bytes")
    return title + ".ct"


def read_exact(stream: BinaryIO, size: int) -> bytes:
    """从带缓冲的编码器输出读取完整字段。"""
    block = stream.read(size)
    if len(block) != size:
        raise ValueError("Truncated Ogg stream")
    return block


def packets(stream: BinaryIO) -> Iterator[bytes]:
    """按分段表重组单个逻辑流，允许元数据跨页，拒绝缺页和不完整结尾。"""
    serial = None
    sequence = 0
    packet = bytearray()
    while True:
        header = read_exact(stream, 27)
        flags = header[5]
        if header[:5] != b"OggS\x00" or flags & ~7:
            raise ValueError("Invalid Ogg page")
        if serial is None:
            serial = header[14:18]
        if (header[14:18] != serial or int.from_bytes(header[18:22], "little") != sequence
                or bool(flags & 2) != (sequence == 0) or bool(flags & 1) != bool(packet)):
            raise ValueError("Unexpected Ogg page sequence")
        sequence += 1
        for size in read_exact(stream, header[26]):
            packet.extend(read_exact(stream, size))
            if len(packet) > 65536:
                raise ValueError("Oversized Ogg packet")
            if size < 255:
                yield bytes(packet)
                packet.clear()
        if flags & 4:
            if packet or stream.read(1):
                raise ValueError("Invalid end of Ogg stream")
            return


def extract(stream: BinaryIO, output: BinaryIO) -> int:
    """检查两个头包，仅把完整的 20 毫秒定长包写入临时文件。"""
    items = packets(stream)
    head = next(items, b"")
    if len(head) != 19 or not head.startswith(b"OpusHead\x01\x01") or head[18] != 0:
        raise ValueError("Expected mono Opus header")
    if not next(items, b"").startswith(b"OpusTags"):
        raise ValueError("Missing Opus tags")
    count = 0
    for packet in items:
        if len(packet) != PACKET_BYTES:
            raise ValueError("Expected 120 bytes per Opus packet")
        count += 1
        if count * PACKET_BYTES > MAX_BYTES:
            raise ValueError("Track exceeds the server size limit")
        output.write(packet)
    if not count:
        raise ValueError("Empty track")
    return count


def encode(source: BinaryIO, output: BinaryIO, *, scan: bool = False) -> int:
    """解析与转码并行进行，失败时终止子进程，禁止发布部分结果。"""
    command = COMMAND.copy()
    if scan:
        # 仅允许读取传入的普通文件描述符，允许回读尾部索引，不把源路径交给编码器。
        command[command.index("pipe")] = "fd"
        command[command.index("pipe:0")] = "fd:"
    with subprocess.Popen(command, stdin=source, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL if scan else None) as process:
        try:
            count = extract(process.stdout, output)
            if process.wait() != 0:
                raise ValueError("FFmpeg conversion failed")
            return count
        finally:
            if process.poll() is None:
                process.kill()


def prepare(value: str, title: str | None) -> tuple[Path, int]:
    """在媒体目录内写临时文件，用硬链接原子发布，拒绝覆盖已有标题。"""
    source = local_file(value)
    root = Path("media")
    target = root / filename(Path(value).stem if title is None else title)
    root.mkdir(exist_ok=True)
    if target.exists():
        raise FileExistsError("Title already exists. Choose a different --title")
    with source.open("rb") as data:
        temp = tempfile.NamedTemporaryFile(dir=root, suffix=".part", delete=False)
        try:
            with temp:
                count = encode(data, temp)
            # 临时文件默认 0600。完成后允许同组的只读容器读取，不授予其他用户权限。
            if os.name == "posix":
                os.chmod(temp.name, 0o640)
            os.link(temp.name, target)
        finally:
            Path(temp.name).unlink(missing_ok=True)
    return target, count


def main() -> int:
    """解析命令行，输出文件名和按整包计算的播放时长。"""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", metavar="INPUT", help="已有的本地音频文件")
    parser.add_argument("--title", help="媒体标题，默认采用输入文件名的主干")
    args = parser.parse_args()
    try:
        target, count = prepare(args.input, args.title)
    except (OSError, ValueError) as error:
        logging.error("%s", error)
        return 1
    print(f"{target}  {count} packets  {count * 20} ms")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
