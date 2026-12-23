# 导入本地媒体

[English](import.en.md)

## 准备和运行

在服务端项目根目录执行。需要 Python 3.10 或更高版本，以及可从命令行调用且已启用 libopus 的 FFmpeg。只导入你有权使用的本地文件。项目不提供示例音源。

~~~sh
python tools/prepare.py INPUT
python tools/prepare.py INPUT --title "自定义标题"
~~~

将 `INPUT` 替换为现有文件路径，以上两种命令任选其一。脚本读取第一条音轨。输入可以是 WAV、FLAC、MP3、Ogg、AAC 或可顺序读取的 MP4/M4A。部分容器需要回读，管道输入无法处理这类文件，遇到此情况请使用本地 WAV 或 FLAC 文件。

脚本打开普通文件后只向 FFmpeg 提供标准输入，限制输入协议为 `pipe`，并限制可用解封装器。URL、UNC 路径和播放列表不受支持。请将文件放在本地磁盘上，勿使用网络挂载目录。[FFmpeg 协议选项](https://ffmpeg.org/ffmpeg-protocols.html#Protocol-Options)和[容器选项](https://ffmpeg.org/ffmpeg-formats.html#Format-Options)说明了输入限制的作用。

## 文件名和发布

- 输出为当前目录下的 `media/<标题>.ct`。默认标题是输入文件名去掉最后一段扩展名，也可用 `--title` 指定。脚本固定写入 `media`，不读取 `CT_MEDIA`。服务端需指向同一目录。
- 标题长度为 1 到 180 个 UTF-8 字节。禁止首尾空白、首尾句点、保留设备名、控制字符、格式控制字符和 `< > : " / \ | ? *`。
- 转码成功且包校验通过后，工具用同目录硬链接一次性发布新文件。文件系统必须支持硬链接。已有标题不会被覆盖，失败会清理临时文件。原始文件保持不变。
- 导入后重启服务端以刷新媒体索引。字节内容完全相同的文件共用一个内容标识，修改标题不会改变这个标识。

## 格式和时长

编码器输出 24 kHz 单声道 Opus，固定码率 48 kbit/s，每包 20 ms。脚本流式重组 Ogg 包，去掉 `OpusHead` 和 `OpusTags`，逐包检查长度为 120 字节。输出至少包含一包，单个文件上限为 2 147 483 647 字节。[FFmpeg 的 libopus 参数](https://ffmpeg.org/ffmpeg-codecs.html#libopus)说明了这些编码选项。

服务端按完整包数乘以 20 ms 计算时长。裸包未保存 Ogg 的起始预跳过值和末尾裁剪位置。编码器延迟和尾帧填充会保留，播放时长可能略长于原始文件，不适合要求逐样本无缝衔接的场景。相关时序见 [RFC 7845 第 4 节](https://www.rfc-editor.org/rfc/rfc7845.html#section-4)。

## 自检

~~~sh
python -m unittest discover -s tests -p test_prepare.py -v
~~~

测试使用模拟字节和模拟子进程，覆盖拆包、错误输入、容量上限、发布失败清理及同名保护。真实转码和设备播放需单独验证。
