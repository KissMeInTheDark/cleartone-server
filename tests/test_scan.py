"""扫描测试只使用定长哑字节和模拟编码器。"""

import hashlib
from io import StringIO
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from tools import scan


class ScanTest(unittest.TestCase):
    """每次测试独立的输入目录和数据卷。"""

    def setUp(self):
        self.folder = tempfile.TemporaryDirectory()
        self.addCleanup(self.folder.cleanup)
        self.source = Path(self.folder.name) / "source"
        self.source.mkdir()
        self.data = self.source.parent / "data"
        self.index = self.data / "library.tsv"

    def run_scan(self, **kwargs):
        return scan.scan(str(self.source), str(self.data), **kwargs)

    def add(self, name: str, content: bytes = bytes(120)) -> Path:
        path = self.source / name
        path.parent.mkdir(exist_ok=True, parents=True)
        path.write_bytes(content)
        return path

    @unittest.skipUnless(os.name == "nt", "Windows 的路径与文件句柄时间戳")
    def test_windows_file_identity(self):
        """创建时间与修改时间不同的同一文件也能命中缓存。"""
        path = self.add("track.ct", bytes(range(120)))
        os.utime(path, (100, 100))
        with path.open("rb") as handle:
            self.assertEqual(scan.stamp(path.lstat()), scan.stamp(os.fstat(handle.fileno())))
        self.assertEqual(self.run_scan()["imported"], 1)
        self.assertEqual(self.run_scan()["reused"], 1)

    def test_lifecycle(self):
        """同名不同目录、去重、增量复用、修改和删除。"""
        self.assertEqual(self.run_scan()["tracks"], 0)
        self.assertEqual(self.index.read_bytes(), b"")
        a = self.add("甲/第一章.ct")
        b = self.add("乙/第一章.CT", bytes(range(120)))
        self.add("甲/重复.ct")
        self.add("list.m3u8", b"ignored")
        stats = self.run_scan()
        self.assertEqual((stats["tracks"], stats["imported"], stats["skipped"]), (2, 3, 1))
        expected = "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}\t{p.parent.name}/第一章\n"
                           for p in (b, a))
        self.assertEqual(self.index.read_bytes(), expected.encode())
        with patch.object(scan, "store", side_effect=AssertionError):
            with patch.object(scan, "atomic_write", side_effect=AssertionError):
                self.assertEqual(self.run_scan()["reused"], 3)
        a.write_bytes(b"Z" * 120)
        os.utime(a, (100, 100))
        b.unlink()
        stats = self.run_scan()
        self.assertEqual((stats["tracks"], stats["imported"], stats["reused"]), (2, 1, 1))
        self.assertNotIn("乙", self.index.read_text(encoding="utf-8"))
        self.assertEqual(len(list((self.data / "tracks").glob("*.ct"))), 3)

    def test_empty_and_missing_mount(self):
        """空源默认保护最后一次非空索引，目录缺失时显式清空也不生效。"""
        path = self.add("book.ct")
        self.run_scan()
        original = self.index.read_bytes()
        path.unlink()
        self.assertEqual(self.run_scan()["protected"], 1)
        self.assertEqual(self.index.read_bytes(), original)
        self.source.rmdir()
        with self.assertRaises(ValueError):
            self.run_scan(allow_empty=True)
        self.assertEqual(self.index.read_bytes(), original)
        self.source.mkdir()
        self.run_scan(allow_empty=True)
        self.assertEqual(self.index.read_bytes(), b"")
        self.assertEqual(len(list((self.data / "tracks").glob("*.ct"))), 1)

    def test_invalid_source_and_broken_output(self):
        """单个坏文件不阻塞其他文件，修复缓存时隔离历史失败。"""
        item = self.add("good.ct")
        self.add("bad.ct", b"short")
        self.assertEqual(self.run_scan()["failed"], 1)
        target, = (self.data / "tracks").glob("*.ct")
        target.write_bytes(b"q" * 120)
        os.utime(target, (100, 100))
        self.assertEqual(self.run_scan()["imported"], 1)
        self.assertEqual(target.read_bytes(), item.read_bytes())
        item.write_bytes(b"broken")
        stats = self.run_scan()
        self.assertEqual((stats["failed"], stats["retained"]), (2, 1))
        self.assertTrue(self.index.read_bytes())
        self.assertFalse(list(self.data.rglob("*.part")))

    def test_non_overlapping_roots(self):
        for path in (str(self.source), str(self.source / "data"), "https://example.invalid", "//host/share"):
            with self.assertRaises(ValueError):
                scan.scan(str(self.source), path)
        self.assertFalse(list(self.source.iterdir()))

    def test_failed_traversal_and_lock(self):
        self.add("book.ct")
        self.run_scan()
        original = self.index.read_bytes()
        with scan.writer(self.data), self.assertRaisesRegex(ValueError, "busy"):
            self.run_scan()
        with patch.object(scan, "entries", side_effect=OSError), self.assertRaises(OSError):
            self.run_scan(allow_empty=True)
        self.assertEqual(self.index.read_bytes(), original)

    def test_failed_publication(self):
        """最后一次索引替换失败时保留旧快照，下次扫描可恢复。"""
        self.add("a.ct")
        self.run_scan()
        original = self.index.read_bytes()
        self.add("b.ct", b"B" * 120)
        replace = os.replace

        def write(source, target):
            if target == self.index:
                raise OSError
            replace(source, target)

        with patch.object(scan.os, "replace", side_effect=write), self.assertRaises(OSError):
            self.run_scan()
        self.assertEqual(self.index.read_bytes(), original)
        self.assertFalse(list(self.data.rglob("*.part")))
        self.assertEqual(self.run_scan()["tracks"], 2)

    @unittest.skipUnless(os.name == "posix", "容器文件系统测试")
    def test_no_links_or_special_files(self):
        external = self.source.parent / "outside"
        external.mkdir()
        item = external / "hidden.ct"
        item.write_bytes(bytes(120))
        (self.source / "alias.ct").symlink_to(item)
        (self.source / "dir").symlink_to(external, target_is_directory=True)
        os.mkfifo(self.source / "fifo.ct")
        self.add("ok\ntitle\t.ct")
        self.assertEqual(self.run_scan()["tracks"], 1)
        self.assertEqual(self.index.read_text().split("\t")[1], "ok title\n")
        with self.assertRaises(ValueError):
            scan.scan(str(self.source / "dir"), str(self.data))

    def test_mock_conversion_and_redaction(self):
        """失败信息和文件列表都不应泄漏到日志。"""
        self.add("private/track.m4a", b"input")
        self.add("private/unreadable.wav", b"bad")

        def encode(source, output, *, scan):
            self.assertTrue(scan)
            if source.read() != b"input":
                raise OSError("private")
            output.write(bytes(120))

        with patch.object(scan.prepare, "encode", side_effect=encode), patch("sys.stdout", new_callable=StringIO) as log:
            with patch("sys.argv", ["scan", "--source", str(self.source), "--data", str(self.data)]):
                self.assertEqual(scan.main(), 0)
            self.assertNotIn("private", log.getvalue())
            self.assertIn("failed=1", log.getvalue())
            self.assertIn("tracks=1", log.getvalue())


if __name__ == "__main__":
    unittest.main()
