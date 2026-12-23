"""只用哑字节验证导入协议，不调用外部编码器。"""

from io import BytesIO
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from tools import prepare


HEAD = b"OpusHead\x01\x01" + bytes(9)
TAGS = b"OpusTags" + bytes(8)
PAYLOAD = b"X" * 120


def page(index: int, flags: int, *segments: bytes) -> bytes:
    """构造用于管道解析测试的单页，保留流序号和分段长度。"""
    header = bytearray(27)
    header[:4] = b"OggS"
    header[5] = flags
    header[18:22] = index.to_bytes(4, "little")
    header[26] = len(segments)
    return bytes(header) + bytes(map(len, segments)) + b"".join(segments)


PREFIX = page(0, 2, HEAD) + page(1, 0, TAGS)
COMPLETE = PREFIX + page(2, 4, PAYLOAD, PAYLOAD)


class ImportTest(unittest.TestCase):
    """覆盖边界输入、协议错误和文件发布失败。"""

    def test_continued_tags(self):
        """跨页标签和同页多个包不能泄漏到原始输出。"""
        tags = TAGS.ljust(255, b"x")
        data = page(0, 2, HEAD) + page(1, 0, tags) + page(2, 5, b"end", PAYLOAD, PAYLOAD)
        out = BytesIO()
        self.assertEqual(prepare.extract(BytesIO(data), out), 2)
        self.assertEqual(out.getvalue(), PAYLOAD * 2)

    def test_bad_streams(self):
        """不完整、错序、额外数据、错误头部或包长均须失败。"""
        for data in (
            b"", COMPLETE[:-1], COMPLETE + b"x", PREFIX, PREFIX + page(2, 4),
            COMPLETE.replace(b"OpusHead", b"NotAHead"),
            COMPLETE.replace(b"OpusTags", b"NotATags"),
            PREFIX + page(3, 4, PAYLOAD), PREFIX + page(2, 5, PAYLOAD),
            PREFIX + page(2, 4, PAYLOAD[:-1]), PREFIX + page(2, 4, PAYLOAD + b"x"),
            PREFIX + page(2, 4, bytes(255)),
        ):
            with self.assertRaises(ValueError):
                prepare.extract(BytesIO(data), BytesIO())

    def test_limit(self):
        """上限检查在写入超限包之前触发。"""
        out = BytesIO()
        with patch.object(prepare, "MAX_BYTES", 239), self.assertRaises(ValueError):
            prepare.extract(BytesIO(COMPLETE), out)
        self.assertEqual(out.getvalue(), PAYLOAD)

    def test_paths(self):
        """危险路径不进入文件读取或编码阶段。"""
        for value in ("https://example.invalid/a", "pipe:0", "file:track", "//host/share", r"\\host\share"):
            with self.assertRaises(ValueError):
                prepare.local_file(value)
        for title in ("", " ", " a", "a.", ".a", "../a", "a/b", "a\\b", "x:", "con", "LPT1.ext", "x\n", "曲" * 61):
            with self.assertRaises(ValueError):
                prepare.filename(title)
        self.assertEqual(prepare.filename("本地 01"), "本地 01.ct")

    @patch("tools.prepare.subprocess.Popen")
    def test_scan_input(self, popen):
        """扫描模式使用可回读的文件描述符，禁止编码器访问其他协议。"""
        process = popen.return_value.__enter__.return_value
        process.stdout = BytesIO(COMPLETE)
        process.wait.return_value = 0
        self.assertEqual(prepare.encode(BytesIO(), BytesIO(), scan=True), 2)
        cmd = popen.call_args.args[0]
        self.assertEqual(cmd[cmd.index("-protocol_whitelist") + 1], "fd")
        self.assertEqual(cmd[cmd.index("-i") + 1], "fd:")
        self.assertIsNotNone(popen.call_args.kwargs["stderr"])

    @patch("tools.prepare.subprocess.Popen")
    def test_publication(self, popen):
        """只有格式正确且子进程成功时才发布，重跑不能覆盖已有文件。"""
        with tempfile.TemporaryDirectory() as folder:
            original = Path.cwd()
            try:
                os.chdir(folder)
                source = Path("测试.input")
                source.write_bytes(b"dummy")
                process = popen.return_value.__enter__.return_value
                process.stdout = BytesIO(COMPLETE)
                process.wait.return_value = 0
                target, count = prepare.prepare(str(source), None)
                self.assertEqual(target, Path("media/测试.ct"))
                self.assertEqual(count, 2)
                self.assertEqual(target.read_bytes(), PAYLOAD * 2)
                cmd = popen.call_args.args[0]
                self.assertEqual(cmd[cmd.index("-protocol_whitelist") + 1], "pipe")
                self.assertEqual(cmd[cmd.index("-i") + 1], "pipe:0")
                self.assertNotIn(str(source), cmd)
                with self.assertRaises(FileExistsError):
                    prepare.prepare(str(source), None)
                self.assertEqual(popen.call_count, 1)
                process.stdout = BytesIO(COMPLETE)
                process.wait.return_value = 1
                with self.assertRaises(ValueError):
                    prepare.prepare(str(source), "失败")
                process.stdout = BytesIO(COMPLETE[:-1])
                process.poll.return_value = None
                with self.assertRaises(ValueError):
                    prepare.prepare(str(source), "截断")
                process.kill.assert_called_once()
                self.assertEqual(list(target.parent.iterdir()), [target])
                self.assertEqual(source.read_bytes(), b"dummy")
            finally:
                os.chdir(original)


if __name__ == "__main__":
    unittest.main()
