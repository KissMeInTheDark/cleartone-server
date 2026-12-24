# Build, verify and publish

[简体中文](build.md) · [Deployment](deploy.en.md) · [Measurements](performance.en.md) · [Workflow](../.github/workflows/ci.yml)

## Choose a download

For a normal installation, download `cleartone-server-0.4.0-compose.zip` and `SHA256SUMS` from the public **Releases** page. Public release assets require no GitHub login and have no Actions artifact retention period.

| Asset | Use |
| --- | --- |
| `cleartone-server-VERSION-compose.zip` | Linux containers. Includes both architectures, a runtime Dockerfile, sample configuration, import tools and bilingual instructions |
| `cleartone-linux-amd64` | Linux x86-64 executable |
| `cleartone-linux-arm64` | Linux ARM64 executable |
| `cleartone-windows-amd64.exe` | Windows x86-64 executable |
| `GO-LICENSE.txt` | Keep this Go license when redistributing binaries |
| `SHA256SUMS` | Digests of the five files above |

Each executable contains the console. Choose Compose for automatic conversion. GitHub's **Source code** downloads are for building. Verify all downloads with `sha256sum -c SHA256SUMS`. For a subset use `sha256sum -c SHA256SUMS --ignore-missing` and check the expected file says OK. On Windows compare `Get-FileHash .\*-compose.zip -Algorithm SHA256` with the matching line from `Get-Content .\SHA256SUMS`.

## Build on your fork

1. Choose **Fork → Create fork**. Review and enable **Actions**. Choose **Server, Compose & Release → Run workflow** and select your branch. Branch pushes and PRs also run checks.
2. Keep the three-part numeric `VERSION` or change it for your build. Commit source or console changes to your fork. Keep endpoints, keys, media and `.env` on the deployment host.
3. Check the commit and results. Download **Artifacts → cleartone-server** and extract the outer archive to get all six files. Actions downloads require login and have a 14-day retention setting. Use tag publishing below for public distribution.

## Build locally with Docker

Extract a **Code → Download ZIP** or **Source code** archive. From the directory with the Dockerfile, run the following with Docker Buildx and internet access for images and packages.

~~~sh
docker buildx build --target assets --output type=local,dest=dist .
~~~

Use a clean `dist/` for each build. To run from source directly, use `docker compose up -d --build --wait` and follow the [deployment guide](deploy.en.md).

## Native development

CI uses Go 1.27.5. The server uses only the standard library. Packaging and import tests need Python 3.10+. On Windows substitute `python` for `python3` if needed.

~~~sh
go test -count=1 ./...
go vet ./...
python3 -m unittest discover -s tests -p 'test_*.py' -v
python3 tools/package_release.py
~~~

On supported hosts run `go test -race -count=1 ./...`. For a native-only build use `go build -trimpath -buildvcs=false -o cleartone-server .` and add `.exe` on Windows. Check `--version`. The packager disables CGO, strips paths and VCS metadata and includes explicitly listed files. ZIP timestamps vary. Use checksums from the same build.

## Publish a release

Review the tested commit, set an unused `VERSION` and push the commit. For example, if `VERSION` contains `0.4.0` and that tag is unused in your fork, run the following on the intended revision.

~~~sh
git tag v0.4.0
git push origin v0.4.0
~~~

Only a `v*` tag push can publish. CI checks the version, Go races, importer, both source and ZIP installations, silent audio conversion on a read-only mount, index and credential persistence and browser interaction. The release job verifies tag identity and checksums before uploading the same tested files with GitHub's automatic token. Normal tests are read-only. Allow contents write for the release job. Personal tokens are unnecessary. Use a new version for fixes and leave published tags in place.
