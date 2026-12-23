# Importing local media

[简体中文](import.md)

## Prerequisites and usage

Run the tool from the server project root. It requires Python 3.10 or later and an FFmpeg executable on PATH with libopus enabled. Only import local files you have permission to use. The project includes no sample recordings.

~~~sh
python tools/prepare.py INPUT
python tools/prepare.py INPUT --title "Custom title"
~~~

Choose one command and replace `INPUT` with the path to an existing file. The tool reads the first audio stream. Accepted formats include WAV, FLAC, MP3, Ogg, AAC and streamable MP4/M4A. Some containers require seeking, which the input pipe cannot provide. In that case, use a local WAV or FLAC file.

The tool opens a regular file and passes it to FFmpeg on standard input. It allows only the `pipe` input protocol and a fixed list of demuxers. URLs, UNC paths and playlists are unsupported. Keep input files on local storage and avoid network mounts. See the FFmpeg [protocol options](https://ffmpeg.org/ffmpeg-protocols.html#Protocol-Options) and [format options](https://ffmpeg.org/ffmpeg-formats.html#Format-Options) for details.

## Naming and publication

- The destination is `media/<title>.ct` under the current directory. The default title is the input filename without its last extension. Use `--title` to override it. The tool always writes to `media` and ignores `CT_MEDIA`. Point the server at the same directory.
- Titles must contain 1 to 180 UTF-8 bytes. Leading or trailing whitespace or dots, reserved device names, control and formatting characters, and `< > : " / \ | ? *` are forbidden.
- After successful encoding and packet validation, the tool publishes the file atomically with a hard link in the same directory. The filesystem must support hard links. The tool refuses to overwrite existing titles, removes temporary files on failure and leaves the source unchanged.
- Restart the server after importing to refresh its index. Byte-identical files share one content identifier. Changing the title does not change that identifier.

## Format and duration

The encoder produces 24 kHz mono Opus at a constant 48 kbit/s with 20 ms packets. The tool reassembles Ogg packets as they arrive, strips `OpusHead` and `OpusTags` and checks each remaining packet for exactly 120 bytes. Each file must contain at least one packet and cannot exceed 2,147,483,647 bytes. See the [FFmpeg libopus options](https://ffmpeg.org/ffmpeg-codecs.html#libopus) for the encoder settings.

The server multiplies the packet count by 20 ms to calculate duration. Raw packets omit the Ogg pre-skip and end trimming information. Encoder delay and final-frame padding remain, so playback may be slightly longer than the source. Avoid this format when sample-accurate gapless transitions are required. See [RFC 7845, section 4](https://www.rfc-editor.org/rfc/rfc7845.html#section-4) for the timing rules.

## Self-test

~~~sh
python -m unittest discover -s tests -p test_prepare.py -v
~~~

Tests use dummy bytes and a mock subprocess to check packet extraction, invalid inputs, size limits, cleanup and overwrite protection. Verify actual encoding and device playback separately.
