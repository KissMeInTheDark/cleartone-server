# Build a JAR, Compose ZIP and GitHub Release

[简体中文](build.md) · [Deployment](deploy.en.md) · [Overview](../README.en.md)

## Assets

- `cleartone-server-0.2.0-compose.zip` is recommended for Docker users. It contains a tested JAR, runtime Dockerfile, Compose file, settings template, scanner and manuals.
- `cleartone.jar` is the standalone Java 25 web application. Automatic conversion of ordinary media uses the Compose environment.
- `SHA256SUMS` covers both files. The Source code links contain the development project.

## Build in your fork

1. Choose **Fork → Create fork**. Review and enable Actions in your own repository.
2. Optionally edit `VERSION`. Use a single three-part numeric value, e.g. `0.2.0`. Keep local settings, paths, keys and media out of Git.
3. Push changes or open **Actions → Server, Compose & Release → Run workflow** and choose a branch.
4. Verify the commit and test results. Download **Artifacts → cleartone-server** and extract the outer download to find all three assets. Extract the inner Compose ZIP to install. Sign-in is required and retention is 14 days. Branch pushes and manual runs only produce artifacts.
5. Use a matching version tag for a Release in your own repository.

## Build from downloaded source with Docker

Choose **Code → Download ZIP** or download Source code from a release. Extract the folder and run from its root with Docker Buildx and Linux containers.

~~~sh
docker buildx build --target assets --output type=local,dest=dist .
~~~

No local JDK, Python or Git is required. The first build downloads base images and public Gradle and Maven dependencies. Assets are written to `dist/`. For direct source deployment use `docker compose up -d --build --wait`.

## With developer tools

Install Java 25 and Python 3.10+. The Gradle Wrapper includes the distribution checksum. Kotlin 2.4.21 and Spring Boot 4.2.0 are pinned.

~~~sh
./gradlew test bootJar
python3 -m unittest discover -s tests -p 'test_*.py' -v
python3 tools/package_release.py
cd dist
sha256sum -c SHA256SUMS
~~~

On Windows use `.\gradlew.bat test bootJar` and `python tools/package_release.py`. Compare `Get-FileHash .\dist\cleartone.jar, .\dist\*-compose.zip -Algorithm SHA256` with `Get-Content .\dist\SHA256SUMS`. ZIP timestamps may vary. The JAR inside the deployment package must match the separate JAR in the same batch.

## Publish

Check Actions and the target commit first. Set a new `VERSION`, then push a matching unused tag. For example, for your own initial 0.2.0 release run `git tag v0.2.0` and `git push origin v0.2.0`.

Tag builds reject mismatched versions. A fresh installation from the ZIP validates read-only input, silent-file conversion, live indexing, persistent credentials and browser controls. The release job downloads the tested assets from the same run, verifies checksums and creates a Release using the GitHub-provided token. Only that job has repository write access. Organization policy must permit it. No personal token is needed. Use a new version for fixes.
