#!/usr/bin/env python3
"""Static guardrails for the Docker build context and deployment contract."""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]


def fail(message):
    print(f"Docker context check: {message}", file=sys.stderr)
    raise SystemExit(1)


ignore = set((ROOT / ".dockerignore").read_text(encoding="utf-8").splitlines())
required_patterns = {
    ".git", ".github", ".env", ".env.*", "**/.env", "**/.env.*",
    "secrets/", "**/secrets/", "cookies.txt", "**/cookies.txt",
    "*.cookies", "**/*.cookies", ".ssh/", "**/.ssh/", "id_rsa*", "id_ed25519*",
    "*.pem", "**/*.pem", "*.key", "**/*.key", "*.crt", "**/*.crt",
    "*.cer", "**/*.cer", "*.p12", "**/*.p12", "*.pfx", "**/*.pfx",
    "*.der", "**/*.der", "data/", "music_library/", "music/", "tmp_downloads/",
    "*.db", "*.db-*", "**/*.db", "**/*.db-*", "*.sqlite", "*.sqlite-*",
    "**/*.sqlite", "**/*.sqlite-*", "*.sqlite3", "*.sqlite3-*",
    "**/*.sqlite3", "**/*.sqlite3-*", "*.wal", "*.shm", "*.journal",
    "bin/", "node_modules/", "**/node_modules/", "frontend/dist/", "web/dist/",
    "dist/", "coverage/", "playwright-report/", "test-results/", ".vite/",
    ".turbo/", "logs/", "*.log", "**/*.log", ".DS_Store",
}
missing = sorted(required_patterns - ignore)
if missing:
    fail(f".dockerignore is missing exclusions: {', '.join(missing)}")

dockerfile = (ROOT / "Dockerfile").read_text(encoding="utf-8")
required_dockerfile = [
    "# syntax=docker/dockerfile:1.7@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e",
    "ARG NODE_IMAGE=node:24.24.0-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8",
    "ARG GO_IMAGE=golang:1.26.0-bookworm@sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c",
    "ARG DEBIAN_IMAGE=debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0",
    "FROM ${NODE_IMAGE} AS frontend-build",
    "FROM ${GO_IMAGE} AS backend-build",
    "FROM ${DEBIAN_IMAGE} AS runtime-tools",
    "FROM ${DEBIAN_IMAGE} AS runtime",
                "pnpm@11.25.0",
    "COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./frontend/",
    "WORKDIR /src/frontend",
    "pnpm install --frozen-lockfile",
    'test "$(pnpm --version)" = "11.25.0"',
    "COPY --from=frontend-build /src/web/dist ./web/dist",
    "go build -tags production",
    "CGO_ENABLED=0",
    "ffmpeg=@@{FFMPEG_VERSION}",
    "curl=@@{CURL_VERSION}",
    "yt-dlp --version",
    "deno --version",
    "USER @@{APP_UID}:@@{APP_GID}",
    "ARG DOCKER_CONTEXT_SMOKE_NONCE=none",
    "STOPSIGNAL SIGTERM",
    "HEALTHCHECK",
    "/api/health",
    'ENTRYPOINT ["/usr/local/bin/music-manager"]',
]
for value in required_dockerfile:
    value = value.replace("@@{", chr(36) + "{")
    if value not in dockerfile:
        fail(f"Dockerfile is missing required contract: {value}")

sentinels = [
    "/src/.env", "/src/.env.docker", "/src/.env.kex41-smoke",
    "/src/cookies.txt", "/src/secrets/yt-dlp-cookies.txt", "/src/data/kex41-smoke.sqlite",
    "/src/music_library/kex41-smoke.mp3", "/src/tmp_downloads/kex41-smoke.tmp",
    "/src/bin/kex41-smoke", "/src/node_modules/kex41-smoke",
    "/src/frontend/node_modules/kex41-smoke", "/src/frontend/dist/kex41-smoke",
    "/src/web/dist/kex41-smoke",
]
for path in sentinels:
    if f"test ! -e {path}" not in dockerfile:
        fail(f"Dockerfile does not verify excluded context fixture {path}")

compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
service_names = re.findall(r"(?m)^  ([a-zA-Z0-9_-]+):\s*$", compose)
if service_names != ["music-service"]:
    fail(f"Compose must define exactly one service, found {service_names}")
for forbidden in ("nginx:", "postgres:", "frontend:", "api:"):
    if forbidden in compose:
        fail(f"unexpected separate service/container: {forbidden}")
for required in ("HOST: \"0.0.0.0\"", "DATABASE_PATH: /data/library.db",
                 "MUSIC_DIR: /music", "TMP_DIR: /tmp_downloads",
                 "restart: unless-stopped", "init: true", "stop_grace_period: 30s",
                 "read_only: true", "no-new-privileges:true", "create_host_path: false"):
    if required not in compose:
        fail(f"compose.yaml is missing {required}")

env_sample = (ROOT / ".env.docker.example").read_text(encoding="utf-8")
if re.search(r"(?m)^\s*ADMIN_(?:LOGIN|PASSWORD_HASH)\s*=", env_sample):
    fail("legacy ADMIN_* values must not be required by Docker environment sample")
if "SECRET_KEY=" not in env_sample:
    fail("Docker environment sample must expose the current app secret setting")

cookies_override = (ROOT / "compose.cookies.yaml").read_text(encoding="utf-8")
if "read_only: true" not in cookies_override or "create_host_path: false" not in cookies_override:
    fail("optional yt-dlp cookies mount must be read-only and fail on missing source")

app_smoke = (ROOT / "scripts/smoke-docker-app.sh").read_text(encoding="utf-8")
for required in (
    "bootstrap-admin", "/api/health", "/api/auth/register", "/api/auth/login",
    "/api/auth/me", "/api/files/rename", "library_files=true",
    "--prepare-sqlite-snapshot", "--force-recreate", "Server stopped.", "TMPDIR=/yt-dlp-tmp", "cmd/passwordhash", "authenticated false", "ADMIN_PASSWORD_HASH=", "ADMIN_TEST_PASSWORD", "sudo -n rm -rf",
    "--enable-file-urls", "kex41-ytdlp-download.mp3", "golang:1.26.0-bookworm@sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c",
):
    if required not in app_smoke:
        fail(f"application runtime smoke is missing required acceptance: {required}")
if "chmod 0777" in app_smoke or 'chown "$APP_UID:$APP_GID"' not in app_smoke:
    fail("application smoke bind mounts must use narrow UID/GID ownership, never chmod 0777")
if "$2a$" in app_smoke:
    fail("application smoke must generate its bcrypt fixture, not hard-code a hash")
if app_smoke.count(r'password\":\"$ADMIN_TEST_PASSWORD\"') < 2:
    fail("admin login must expand the generated smoke password in both login requests")
if '-v "$ROOT_DIR:/src:ro"' in app_smoke:
    fail("password hash helper must not mount the full repository and expose env/cookies to its container")
for mount in (
    '-v "$ROOT_DIR/go.mod:/src/go.mod:ro"',
    '-v "$ROOT_DIR/go.sum:/src/go.sum:ro"',
    '-v "$ROOT_DIR/cmd/passwordhash:/src/cmd/passwordhash:ro"',
    '-v "$ROOT_DIR/internal/core/auth:/src/internal/core/auth:ro"',
):
    if mount not in app_smoke:
        fail(f"password hash helper is missing its minimal read-only source mount: {mount}")

print("Docker context and static deployment contract: PASS")
