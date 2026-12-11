# syntax=docker/dockerfile:1.7@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e

# Pin base images to immutable manifests; update the version tag and digest together.
ARG NODE_IMAGE=node:24.24.0-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8
ARG GO_IMAGE=golang:1.26.0-bookworm@sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c
ARG DEBIAN_IMAGE=debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

FROM ${NODE_IMAGE} AS frontend-build
WORKDIR /src
RUN npm install --global pnpm@11.25.0

COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./frontend/
WORKDIR /src/frontend
RUN test "$(pnpm --version)" = "11.25.0"
RUN --mount=type=cache,id=music-service-pnpm,target=/pnpm/store \
    pnpm config set store-dir /pnpm/store && \
    pnpm install --frozen-lockfile

COPY frontend/ ./
RUN pnpm build


FROM ${GO_IMAGE} AS backend-build
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,id=music-service-go-mod,target=/go/pkg/mod \
    go mod download

COPY . .

# These fixtures are created only by the Docker CI job. Their absence here
# proves that .dockerignore filtered secrets and local/user data from context.
ARG DOCKER_CONTEXT_SMOKE_NONCE=none
RUN test -n "$DOCKER_CONTEXT_SMOKE_NONCE" \
    && test ! -e /src/.env \
    && test ! -e /src/.env.docker \
    && test ! -e /src/.env.kex41-smoke \
    && test ! -e /src/cookies.txt \
    && test ! -e /src/secrets/yt-dlp-cookies.txt \
    && test ! -e /src/data/kex41-smoke.sqlite \
    && test ! -e /src/music_library/kex41-smoke.mp3 \
    && test ! -e /src/tmp_downloads/kex41-smoke.tmp \
    && test ! -e /src/bin/kex41-smoke \
    && test ! -e /src/node_modules/kex41-smoke \
    && test ! -e /src/frontend/node_modules/kex41-smoke \
    && test ! -e /src/frontend/dist/kex41-smoke \
    && test ! -e /src/web/dist/kex41-smoke

COPY --from=frontend-build /src/web/dist ./web/dist

RUN --mount=type=cache,id=music-service-go-mod,target=/go/pkg/mod \
    --mount=type=cache,id=music-service-go-build,target=/root/.cache/go-build \
    go run ./cmd/verify-frontend && \
    mkdir -p /out && \
    CGO_ENABLED=0 go build -tags production -trimpath \
      -ldflags="-s -w" -o /out/music-manager ./cmd/server


# Download and verify the standalone runtime binaries in a throwaway stage.
FROM ${DEBIAN_IMAGE} AS runtime-tools
ARG DENO_VERSION=2.9.9
ARG DENO_SHA256=96d071a7efe3104f3aab665ea4cfd7be8268a9b0e1ecdb4648b0108da91dd909
ARG YTDLP_VERSION=2026.12.06
ARG YTDLP_SHA256=babeaad74de6d6457ea026b3934fff8de57e0d65a353d93895957af07c427046

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl unzip \
    && rm -rf /var/lib/apt/lists/*

RUN set -eux; \
    curl -fsSLo /tmp/deno.zip \
      "https://github.com/denoland/deno/releases/download/v${DENO_VERSION}/deno-x86_64-unknown-linux-gnu.zip"; \
    printf '%s  %s\n' "$DENO_SHA256" /tmp/deno.zip | sha256sum -c -; \
    unzip -p /tmp/deno.zip deno > /usr/local/bin/deno; \
    chmod 0755 /usr/local/bin/deno; \
    rm -f /tmp/deno.zip; \
    curl -fsSLo /usr/local/bin/yt-dlp \
      "https://github.com/yt-dlp/yt-dlp/releases/download/${YTDLP_VERSION}/yt-dlp_linux"; \
    printf '%s  %s\n' "$YTDLP_SHA256" /usr/local/bin/yt-dlp | sha256sum -c -; \
    chmod 0755 /usr/local/bin/yt-dlp; \
    test "$(yt-dlp --version)" = "$YTDLP_VERSION"; \
    deno --version | grep -E "^deno $DENO_VERSION([[:space:]]|$)"


FROM ${DEBIAN_IMAGE} AS runtime
ARG VERSION=dev
ARG VCS_REF=unknown
ARG APP_UID=10001
ARG APP_GID=10001
ARG FFMPEG_VERSION=7:7.1.6-0+deb13u1
ARG CURL_VERSION=8.14.1-2+deb13u7

LABEL org.opencontainers.image.source="https://github.com/kex1tu/music_service" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.version="${VERSION}"

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
      ca-certificates \
      "curl=${CURL_VERSION}" \
      "ffmpeg=${FFMPEG_VERSION}" \
    && rm -rf /var/lib/apt/lists/*

COPY --from=runtime-tools /usr/local/bin/deno /usr/local/bin/deno
COPY --from=runtime-tools /usr/local/bin/yt-dlp /usr/local/bin/yt-dlp
COPY --from=backend-build /out/music-manager /usr/local/bin/music-manager

RUN set -eux; \
    test "$(dpkg-query -W -f='${Version}' ffmpeg)" = "$FFMPEG_VERSION"; \
    test "$(dpkg-query -W -f='${Version}' curl)" = "$CURL_VERSION"; \
    ffmpeg -hide_banner -version; \
    ffprobe -version; \
    ffmpeg -hide_banner -encoders 2>&1 | grep -q libmp3lame; \
    test "$(yt-dlp --version)" = "2026.12.06"; \
    deno --version | grep -E '^deno 2\.9\.9([[:space:]]|$)'; \
    test "$APP_UID" -gt 0; \
    test "$APP_GID" -gt 0; \
    groupadd --gid "$APP_GID" music; \
    useradd --uid "$APP_UID" --gid "$APP_GID" --no-create-home \
      --home-dir /nonexistent --shell /usr/sbin/nologin music; \
    install -d -m 0755 /app /run/secrets; \
    install -d -o "$APP_UID" -g "$APP_GID" -m 0750 /data /music /tmp_downloads; \
    install -d -o "$APP_UID" -g "$APP_GID" -m 1770 /yt-dlp-tmp; \
    chmod 1777 /tmp

ENV HOST=0.0.0.0 \
    PORT=8010 \
    DATABASE_PATH=/data/library.db \
    MUSIC_DIR=/music \
    TMP_DIR=/tmp_downloads \
    YTDLP_COOKIES_PATH=/run/secrets/yt-dlp-cookies.txt \
    HOME=/tmp \
    XDG_CACHE_HOME=/tmp/.cache \
    DENO_DIR=/tmp/deno \
    YTDLP_TMP_DIR=/yt-dlp-tmp

WORKDIR /app
EXPOSE 8010
STOPSIGNAL SIGTERM
USER ${APP_UID}:${APP_GID}

HEALTHCHECK --interval=30s --timeout=5s --start-period=90s --retries=3 \
  CMD curl --fail --silent --show-error --max-time 2 http://127.0.0.1:8010/api/health || exit 1

ENTRYPOINT ["/usr/local/bin/music-manager"]
