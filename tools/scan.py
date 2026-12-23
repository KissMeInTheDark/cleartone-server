"""只读扫描本地音频树，在独立数据卷上原子发布播放列表。"""

import argparse
from collections import Counter
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import tempfile

if __package__:
    from . import prepare
else:
    import prepare


SUPPORTED = {".wav", ".flac", ".mp3", ".m4a", ".mp4", ".aac", ".ogg", ".opus", ".ct"}


def local_dir(value: str) -> Path:
    """拒绝网络路径及含链接的目录，确保两个根目录在写入前互相独立。"""
    path = Path(value)
    if not value or value.startswith(("//", "\\")) or ":" in value[len(path.drive):]:
        raise ValueError("invalid_root")
    if ".." in path.parts:
        raise ValueError("invalid_root")
    path = path.absolute()
    if os.name == "nt":
        from ctypes import windll
        if path.anchor.startswith("\\") or windll.kernel32.GetDriveTypeW(path.anchor) == 4:
            raise ValueError("invalid_root")
    for item in (*reversed(path.parents), path):
        if item.is_symlink() or (hasattr(item, "is_junction") and item.is_junction()):
            raise ValueError("linked_root")
    return path


@contextmanager
def writer(data: Path):
    """进程退出后操作系统自动释放排他锁，锁文件始终保留。"""
    path = data / ".scan.lock"
    if path.is_symlink():
        raise ValueError("linked_lock")
    with path.open("a+b") as handle:
        try:
            if os.name == "nt":
                import msvcrt
                msvcrt.locking(handle.fileno(), msvcrt.LK_NBLCK, 1)
            else:
                import fcntl
                fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError as error:
            raise ValueError("busy") from error
        yield


def atomic_write(path: Path, text: str):
    """同目录替换，读者只会看到一次完整扫描的结果。"""
    temp = tempfile.NamedTemporaryFile(dir=path.parent, suffix=".part", delete=False)
    try:
        with temp:
            temp.write(text.encode("utf-8"))
            temp.flush()
            os.fsync(temp.fileno())
        os.replace(temp.name, path)
    finally:
        Path(temp.name).unlink(missing_ok=True)


def stamp(info: os.stat_result) -> list[int]:
    """比较文件身份、长度和纳秒时间戳，未改动的文件无需重新读取内容。"""
    # Windows 部分版本的 stat 和 fstat 对 ctime 含义不同，两者统一采用创建时间。
    changed = info.st_ctime_ns
    if os.name == "nt":
        changed = getattr(info, "st_birthtime_ns", changed)
    return [info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, changed]


def valid_cache(entry, tracks: Path) -> bool:
    """缓存仅能引用数据卷内未变更的定长文件。"""
    if not isinstance(entry, dict) or not isinstance(entry.get("id"), str):
        return False
    if not re.fullmatch("[0-9a-f]{64}", entry["id"]):
        return False
    try:
        info = (tracks / f"{entry['id']}.ct").lstat()
    except FileNotFoundError:
        return False
    return (stat.S_ISREG(info.st_mode) and 0 < info.st_size <= prepare.MAX_BYTES
            and info.st_size % prepare.PACKET_BYTES == 0 and stamp(info) == entry.get("file"))


def digest(handle) -> str:
    """按块计算裸包内容标识，避免大文件整段进入内存。"""
    h = hashlib.sha256()
    for chunk in iter(lambda: handle.read(1024 * 1024), b""):
        h.update(chunk)
    return h.hexdigest()


def store(source, suffix: str, tracks: Path, before: list[int]) -> dict:
    """转码或复制已有定长文件。只有稳定且完整的输出才能进入内容目录。"""
    temp = tempfile.NamedTemporaryFile(dir=tracks, suffix=".part", delete=False)
    try:
        with temp:
            if suffix == ".ct":
                if not (0 < before[2] <= prepare.MAX_BYTES and before[2] % prepare.PACKET_BYTES == 0):
                    raise ValueError("invalid_ct")
                shutil.copyfileobj(source, temp, 1024 * 1024)
            else:
                prepare.encode(source, temp, scan=True)
            if before != stamp(os.fstat(source.fileno())):
                raise ValueError("changed")
            temp.seek(0)
            key = digest(temp)
            os.fsync(temp.fileno())
        target = tracks / f"{key}.ct"
        if target.is_symlink() or (target.exists() and not target.is_file()):
            raise ValueError("linked_track")
        if target.exists():
            # 同一内容避免重写，使正在播放的流仍可继续续传。
            with target.open("rb") as existing:
                if digest(existing) == key:
                    return {"id": key, "source": before, "file": stamp(os.fstat(existing.fileno()))}
        os.replace(temp.name, target)
        return {"id": key, "source": before, "file": stamp(target.lstat())}
    finally:
        Path(temp.name).unlink(missing_ok=True)


def entries(source: Path):
    """目录读取异常必须向上传递，不能把未遍历的子树判定为已删除。"""
    def stop(error):
        raise error

    if hasattr(os, "fwalk"):
        for root, _, files, directory in os.fwalk(source, onerror=stop, follow_symlinks=False):
            for name in files:
                yield Path(root, name).relative_to(source), name, directory
    else:
        for root, dirs, files in os.walk(source, onerror=stop, followlinks=False):
            dirs[:] = [name for name in dirs if not (
                Path(root, name).lstat().st_file_attributes & stat.FILE_ATTRIBUTE_REPARSE_POINT)]
            for name in files:
                path = Path(root, name)
                yield path.relative_to(source), path, None


def refresh(source: Path, data: Path, allow_empty: bool) -> Counter:
    """单个文件失败保留可复用的上次结果，完整扫描后再更新可见列表。"""
    tracks = data / "tracks"
    cache = data / ".scan-v1.json"
    index = data / "library.tsv"
    if any(item.is_symlink() for item in (tracks, cache, index)):
        raise ValueError("linked_data")
    tracks.mkdir(exist_ok=True)
    counts = Counter()
    try:
        old = json.loads(cache.read_text(encoding="utf-8")) if cache.exists() else {}
        if not isinstance(old, dict):
            raise ValueError
    except ValueError:
        old = {}
        counts["cache_invalid"] += 1
    current = {}
    for relative, name, directory in entries(source):
        suffix = relative.suffix.lower()
        if suffix not in SUPPORTED:
            counts["skipped"] += 1
            continue
        key = relative.as_posix()
        entry = old.get(key)
        cached = valid_cache(entry, tracks)
        try:
            info = os.stat(name, dir_fd=directory, follow_symlinks=False)
            if not stat.S_ISREG(info.st_mode):
                counts["skipped"] += 1
                continue
            before = stamp(info)
            if cached and before == entry.get("source"):
                current[key] = entry
                counts["reused"] += 1
                continue
            flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
            with os.fdopen(os.open(name, flags, dir_fd=directory), "rb") as handle:
                if before != stamp(os.fstat(handle.fileno())):
                    raise ValueError("changed")
                current[key] = store(handle, suffix, tracks, before)
            counts["imported"] += 1
        except (OSError, ValueError) as error:
            counts["failed"] += 1
            counts["io" if isinstance(error, OSError) else "invalid_or_changed"] += 1
            if cached:
                current[key] = entry
                counts["retained"] += 1
    # 只把可显示的相对标题交给服务端，按路径固定选择重复内容的首个标题。
    titles = {}
    for key in sorted(current):
        title = "".join(c if c.isprintable() else " " for c in key.rsplit(".", 1)[0]).strip()
        titles.setdefault(current[key]["id"], title or "Untitled")
    counts["tracks"] = len(titles)
    if not titles and index.exists() and index.stat().st_size and (not allow_empty or counts["failed"]):
        counts["protected"] = 1
        return counts
    listing = "".join(f"{key}\t{title}\n" for key, title in titles.items())
    if current != old or not cache.exists() or counts["cache_invalid"]:
        atomic_write(cache, json.dumps(current, separators=(",", ":")))
    # 原地修复过成品时也要唤醒服务端，未变化的重扫则不触发全库重载。
    if counts["imported"] or not index.exists() or index.read_bytes() != listing.encode("utf-8"):
        atomic_write(index, listing)
    return counts


def scan(source: str, data: str, allow_empty: bool = False) -> Counter:
    """源目录必须已存在，任何输出均位于独立数据目录。"""
    src, dest = local_dir(source), local_dir(data)
    if not src.is_dir() or src == dest or src in dest.parents or dest in src.parents:
        raise ValueError("invalid_roots")
    dest.mkdir(exist_ok=True)
    with writer(dest):
        return refresh(src, dest, allow_empty)


def main() -> int:
    """日志仅报告计数与预定义失败原因，不打印路径或编码器输出。"""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", required=True)
    parser.add_argument("--data", required=True)
    parser.add_argument("--allow-empty", action="store_true", help="允许空源目录发布空列表")
    args = parser.parse_args()
    try:
        counts = scan(args.source, args.data, args.allow_empty)
    except (OSError, ValueError) as error:
        print("scan aborted:", "busy" if str(error) == "busy" else "check_mounts_and_permissions")
        return 1
    fields = ("tracks", "imported", "reused", "failed", "skipped", "retained",
              "io", "invalid_or_changed", "protected", "cache_invalid")
    print("scan", " ".join(f"{field}={counts[field]}" for field in fields))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
