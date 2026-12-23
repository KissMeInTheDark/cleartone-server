# syntax=docker/dockerfile:1
FROM golang:1.27.5-trixie AS source
WORKDIR /work
COPY go.mod VERSION *.go ./
COPY web/ web/
ENV CGO_ENABLED=0 GOTOOLCHAIN=local

FROM source AS build
RUN go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o /out/cleartone-server .

FROM source AS package
RUN apt-get update && apt-get install -y --no-install-recommends python3 && rm -rf /var/lib/apt/lists/*
COPY Dockerfile compose.yaml .env.example LICENSE NOTICE.md ./
COPY tools/ tools/
COPY docs/ docs/
RUN python3 tools/package_release.py

FROM scratch AS assets
COPY --from=package /work/dist/ /

FROM ubuntu:24.04 AS runtime
RUN apt-get update \
    && apt-get install -y --no-install-recommends curl python3 ffmpeg \
    && ffmpeg -hide_banner -protocols 2>/dev/null | grep -w fd \
    && ffmpeg -hide_banner -encoders 2>/dev/null | grep -w libopus \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -o 10001 -g 10001 -m 0750 /data /data/tracks
WORKDIR /app
COPY --from=build /out/cleartone-server ./cleartone-server
COPY --from=build /usr/local/go/LICENSE ./GO-LICENSE.txt
COPY tools/scan.py tools/prepare.py ./tools/
COPY --chmod=755 tools/cleartone /usr/local/bin/cleartone
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cleartone"]
CMD ["start"]
