# syntax=docker/dockerfile:1
# Base images are pinned by digest so a rebuilt release uses the same bytes.
# Bump both the tag and digest together when intentionally upgrading.
FROM node:24-bookworm-slim@sha256:f3690d9da7fcdea20facb2f14f08cbd0f6e442164d8b4bae44f11e850597b48f AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY web/ ./
RUN npm run format:check && npm run check && npm test && npm run build

FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS backend
WORKDIR /src
RUN sed -i 's/^Components: main$/Components: main contrib non-free non-free-firmware/' /etc/apt/sources.list.d/debian.sources \
    && apt-get update \
    && apt-get install -y --no-install-recommends p7zip-full unrar \
    && rm -rf /var/lib/apt/lists/*
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=frontend /src/web/dist ./web/dist
# The HTTP route test reads the client's route table, so the builder stage needs
# that one source file; the rest of web/src stays out of the image.
COPY web/src/App.tsx ./web/src/App.tsx
# The release workflow passes RUN_GO_TESTS=1: the image re-runs the Go suite and
# vet before publishing. Local builds may set it to 0 after running the same
# checks natively.
ARG RUN_GO_TESTS=1
RUN --mount=type=cache,target=/root/.cache/go-build \
    if [ "$RUN_GO_TESTS" = "1" ]; then go test ./... && go vet ./...; fi
ARG VERSION=0.54.97
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/reelscarey ./cmd/reelscarey

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS youtube-tools
COPY scripts/yt-dlp-requirements.txt /tmp/yt-dlp-requirements.txt
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates python3 python3-venv \
    && python3 -m venv /opt/reelscarey-yt-dlp \
    && /opt/reelscarey-yt-dlp/bin/pip install --no-cache-dir --no-deps --require-hashes -r /tmp/yt-dlp-requirements.txt \
    && /opt/reelscarey-yt-dlp/bin/python -m pip uninstall -y pip setuptools

# The TIDAL provider bundles tidaler (AGPL-3.0, https://github.com/maya-doshi/tidaler)
# and its own headless adapter script. Dependencies are installed from the
# hash-verified lock in scripts/tidaler-requirements.txt (regenerate after any
# version bump); scripts/tidal-find-links vendors the two wheels PyPI only
# ships as sdists (pyaes, ratelimit) so the lock verifies end to end.
FROM python:3.12-slim-bookworm@sha256:44cf1793efa7c7a476bb0f2cff81443f4a072c90c1cb127e2924933daa3e8c64 AS tidal-tools
COPY scripts/tidal-provider.py /tmp/tidal-provider.py
COPY scripts/tidaler-requirements.txt /tmp/tidaler-requirements.txt
COPY scripts/tidal-find-links/ /tmp/tidal-find-links/
RUN python3 -m venv /opt/reelscarey-tidal \
    && /opt/reelscarey-tidal/bin/pip install --no-cache-dir --no-deps --require-hashes --find-links /tmp/tidal-find-links -r /tmp/tidaler-requirements.txt \
    && /opt/reelscarey-tidal/bin/python -m pip uninstall -y pip setuptools \
    && mv /tmp/tidal-provider.py /opt/reelscarey-tidal/bin/tidal-provider.py \
    && chmod 755 /opt/reelscarey-tidal/bin/tidal-provider.py

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS runtime
# sabnzbdplus is in Debian's contrib component; par2 is in main. The sources
# line above enables both, and unrar comes from non-free for SABnzbd.
RUN sed -i 's/^Components: main$/Components: main contrib non-free non-free-firmware/' /etc/apt/sources.list.d/debian.sources \
    && apt-get update && apt-get install -y --no-install-recommends ca-certificates ffmpeg libchromaprint-tools mkvtoolnix python3 gosu tzdata qbittorrent-nox sabnzbdplus par2 wireguard-tools iproute2 iptables util-linux p7zip-full unrar \
    && fpcalc -version >/dev/null \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 reelscarey \
    && useradd --uid 10001 --gid 10001 --no-create-home --shell /usr/sbin/nologin reelscarey \
    && mkdir -p /config /media /downloads /youtube-staging /backups /data \
    && chown 10001:10001 /config /media /downloads /youtube-staging /backups /data \
    && chmod 0755 /data
COPY --from=youtube-tools /opt/reelscarey-yt-dlp /opt/reelscarey-yt-dlp
# The TIDAL venv requires Python >=3.12 (tidaler pin), but the runtime's apt
# python3 is 3.11. Copy the interpreter, stdlib and libpython from the
# tidal-tools base image into /usr/local so the venv's absolute symlinks
# resolve; bookworm glibc matches, and apt python3 in /usr/bin is untouched.
COPY --from=tidal-tools /usr/local/bin/python3.12 /usr/local/bin/python3.12
# The venv's symlinks target /usr/local/bin/python3 and /usr/local/bin/python,
# so both must exist beside the real interpreter or every provider call fails.
RUN ln -sf python3.12 /usr/local/bin/python3 && ln -sf python3.12 /usr/local/bin/python
COPY --from=tidal-tools /usr/local/lib/libpython3.12.so.1.0 /usr/local/lib/
COPY --from=tidal-tools /usr/local/lib/python3.12 /usr/local/lib/python3.12
RUN ldconfig
COPY --from=tidal-tools /opt/reelscarey-tidal /opt/reelscarey-tidal
COPY --from=backend /out/reelscarey /usr/local/lib/reelscarey
COPY scripts/container-entrypoint.sh /usr/local/bin/reelscarey
COPY scripts/container-init.py /usr/local/lib/reelscarey-init.py
RUN chmod 755 /usr/local/bin/reelscarey
ENV REELSCAREY_LISTEN_ADDR=0.0.0.0:8787 \
    REELSCAREY_CONFIG_DIR=/config \
    REELSCAREY_MEDIA_DIR=/media \
    REELSCAREY_DOWNLOADS_DIR=/downloads \
    REELSCAREY_LOG_LEVEL=info \
    PYTHONDONTWRITEBYTECODE=1 \
    REELSCAREY_YTDLP_PATH=/opt/reelscarey-yt-dlp/bin/yt-dlp \
    REELSCAREY_TIDAL_PROVIDER=/opt/reelscarey-tidal/bin/tidal-provider.py \
    REELSCAREY_TIDAL_PYTHON=/opt/reelscarey-tidal/bin/python3
USER root
EXPOSE 8787
VOLUME ["/config", "/media", "/downloads", "/youtube-staging", "/backups"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/usr/local/bin/reelscarey", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/reelscarey"]
