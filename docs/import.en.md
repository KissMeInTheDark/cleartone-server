# Importing local media

[简体中文](import.md) · [Deployment](deploy.en.md)

## Using Compose

Put local audio files you have permission to use in `./audio` on the host. To use an existing local directory, set `CT_AUDIO_DIR` in `.env` and run `docker compose up -d` to recreate the service with the updated mount. The following tree illustrates naming only. No recordings are included.

~~~text
audio/
├── Book/
│   ├── Chapter 1.m4a
│   └── Chapter 2.flac
└── Lectures/
    └── Chapter 1.mp3
~~~

Compose mounts the source read-only at `/source`. All outputs and cache files go to the named volume at `/data`. The non-root container account must be able to traverse the source directories, read the files and write to the data volume. Set `CT_AUDIO_DIR` to a directory on the Docker host. URLs are unsupported. For external storage, mount it on the host before starting the container. The incremental scan relies on accurate file sizes and timestamps. Network storage has not been tested.

The server scans recursively at startup. An empty source is valid on first use. After adding, changing or removing files, click Rescan in the web console or run this command without restarting the server.

~~~sh
docker compose exec server cleartone scan
~~~

Titles come from relative paths without the last extension, for example `Book/Chapter 1` and `Lectures/Chapter 1`. Control characters become spaces. Identical outputs share the first title in relative path order. Administrators see these titles, so avoid sensitive information in filenames and directory names.

## Rescanning and troubleshooting

- The first scan processes files sequentially and can take time for large libraries. Subsequent scans reuse results based on file identity, size and modification and status change times for both source and output. Unchanged scans leave the index untouched.
- `imported` counts newly processed files, `reused` counts cache hits and `tracks` counts distinct results from this scan. `skipped` includes unsupported files. Logs contain only counts and error categories.
- `failed` counts file failures. Check permissions and storage for `io`. Check the format, encoding and concurrent edits for `invalid_or_changed`. A valid earlier output remains available and counts toward `retained`. Rescan after correcting the issue.
- `busy` means another scanner holds the lock. A missing source, traversal error or failed index replacement leaves the previous list in place. The new index is published with an atomic replacement in the same directory.
- Removing a source removes its entry on the next scan. Historical outputs stay on the data volume and continue to occupy space. When the source is empty and the old list is nonempty, `protected=1` indicates that the old list was preserved. Run the following command only after confirming the empty directory is intentional and you want to clear the list. An empty result remains protected if files failed to import.

~~~sh
docker compose exec server cleartone scan --allow-empty
~~~

## Format and storage

Supported files include WAV, FLAC, MP3, M4A, MP4, AAC, Ogg, Opus and existing `.ct` files. The scanner selects the first audio stream and passes FFmpeg a seekable [file descriptor](https://ffmpeg.org/ffmpeg-protocols.html#fd), including for M4A files with a trailing index. Only the `fd` input protocol is allowed. Playlists, URLs and external resources are excluded. The scanner skips symbolic links. Existing `.ct` files are copied after checking size and packet alignment only. Use known conforming files.

The output consists of mono Opus at 24 kHz and a constant 48 kbit/s, with 20 ms and 120 bytes per packet. The importer strips `OpusHead` and `OpusTags` and retains complete audio packets. Each file must contain at least one packet and at most 2,147,483,647 bytes. Duration is 20 ms multiplied by the packet count. Encoder delay and final-frame padding remain, so playback may be slightly longer than the source. See [RFC 7845, section 4](https://www.rfc-editor.org/rfc/rfc7845.html#section-4).

`/data/library.tsv` is a headerless UTF-8 file. Each line contains the lowercase SHA-256 hex digest of the raw packets, a tab and the title. The corresponding file is `/data/tracks/<digest>.ct`. Restrict access to the volume because the incremental cache `.scan-v1.json` includes relative filenames. Keep the volume outside the source directory.

## Manual single-file import

To prepare an individual file, run this command in the server project root with Python 3.10+ and FFmpeg with libopus support.

~~~sh
python tools/prepare.py INPUT --title "Chapter 1"
~~~

Replace `INPUT` with a local filename. Omit `--title` to use the input filename stem. Titles must be 1 to 180 UTF-8 bytes. Leading or trailing whitespace and dots, reserved device names, control and formatting characters, and `< > : " / \ | ? *` are forbidden. The tool publishes the new file under `./media` using a hard link, refuses to overwrite an existing name and leaves the source intact. This command retains sequential pipe input. Use the container scanner for files requiring seeks. With the default Compose settings, place the resulting file in `./audio` and rescan.

## Verification

~~~sh
python3 tools/scan.py --source /source --data /data
python3 -m unittest discover -s tests -p 'test_*.py' -v
~~~

The first command runs one scan inside the container. The second runs tests in the source repository with dummy bytes and a mock encoder. The Compose test uses a silent input to verify FFmpeg conversion. Physical playback still needs a device test.
