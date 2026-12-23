# syntax=docker/dockerfile:1
FROM eclipse-temurin:25-jdk-noble AS build
WORKDIR /work
COPY gradle/ gradle/
COPY VERSION gradlew settings.gradle.kts build.gradle.kts ./
COPY src/ src/
RUN --mount=type=cache,target=/root/.gradle sh gradlew --no-daemon bootJar

FROM python:3.12-slim AS package
WORKDIR /work
COPY --from=build /work/build/libs/cleartone.jar build/libs/cleartone.jar
COPY VERSION Dockerfile compose.yaml .env.example LICENSE NOTICE.md ./
COPY tools/ tools/
COPY docs/ docs/
RUN python3 tools/package_release.py

FROM scratch AS assets
COPY --from=package /work/dist/ /

FROM eclipse-temurin:25-jre-noble AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends curl python3 ffmpeg \
    && ffmpeg -hide_banner -protocols 2>/dev/null | grep -w fd \
    && ffmpeg -hide_banner -encoders 2>/dev/null | grep -w libopus \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -o 10001 -g 10001 -m 0750 /data /data/tracks
WORKDIR /app
COPY --from=build /work/build/libs/cleartone.jar ./cleartone.jar
COPY tools/scan.py tools/prepare.py ./tools/
COPY --chmod=755 tools/cleartone /usr/local/bin/cleartone
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cleartone"]
CMD ["start"]
