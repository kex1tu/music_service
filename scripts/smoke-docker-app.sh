#!/usr/bin/env bash
set -Eeuo pipefail

IMAGE="${1:-music-service:local}"
REVISION="${2:-local}"
ENV_FILE="${COMPOSE_ENV_FILE:-.env.docker}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ ! -f "$ENV_FILE" || ! -f ./.env.docker ]]; then
  echo "Docker application smoke requires the configured .env.docker service env file." >&2
  exit 2
fi
command -v docker >/dev/null
command -v curl >/dev/null
command -v python3 >/dev/null
command -v openssl >/dev/null

SMOKE_TMP_DIR="$(mktemp -d)"
PROJECT_NAME="kex41-smoke-$$"
SMOKE_IMAGE_TAG="kex41-smoke-$$"
OVERRIDE_FILE="$SMOKE_TMP_DIR/compose.override.yaml"
BASE_URL=""
CONTAINER_ID=""

compose() {
  docker compose --env-file "$ENV_FILE" -f compose.yaml -f "$OVERRIDE_FILE" -p "$PROJECT_NAME" "$@"
}

cleanup() {
  compose down --remove-orphans >/dev/null 2>&1 || true
  if [[ -d "$SMOKE_TMP_DIR" ]]; then
    if [[ "$(id -u)" == "0" ]]; then
      rm -rf "$SMOKE_TMP_DIR"
    elif command -v sudo >/dev/null && sudo -n true; then
      sudo -n rm -rf "$SMOKE_TMP_DIR"
    else
      rm -rf "$SMOKE_TMP_DIR" || true
    fi
  fi
}
trap cleanup EXIT

mkdir -p "$SMOKE_TMP_DIR/data" "$SMOKE_TMP_DIR/music" "$SMOKE_TMP_DIR/staging"
# Keep permissions narrow: the app UID owns each disposable bind mount, while
# mode 0755 lets the host runner inspect generated test files without write access.
chmod 0755 "$SMOKE_TMP_DIR/data" "$SMOKE_TMP_DIR/music" "$SMOKE_TMP_DIR/staging"

APP_IDENTITY="$(docker image inspect --format '{{.Config.User}}' "$IMAGE")"
if [[ "$APP_IDENTITY" =~ ^([1-9][0-9]*):([1-9][0-9]*)$ ]]; then
  APP_UID="${BASH_REMATCH[1]}"
  APP_GID="${BASH_REMATCH[2]}"
else
  echo "Image must declare a numeric non-root UID:GID, got: $APP_IDENTITY" >&2
  exit 1
fi

HOST_UID="$(id -u)"
HOST_GID="$(id -g)"
if [[ "$HOST_UID:$HOST_GID" != "$APP_UID:$APP_GID" ]]; then
  if [[ "$HOST_UID" == "0" ]]; then
    chown "$APP_UID:$APP_GID" "$SMOKE_TMP_DIR/data" "$SMOKE_TMP_DIR/music" "$SMOKE_TMP_DIR/staging"
  elif command -v sudo >/dev/null && sudo -n true; then
    sudo -n chown "$APP_UID:$APP_GID" "$SMOKE_TMP_DIR/data" "$SMOKE_TMP_DIR/music" "$SMOKE_TMP_DIR/staging"
  else
    echo "Cannot set test bind-mount ownership to image UID:GID $APP_UID:$APP_GID. Run with passwordless sudo or build with PUID/PGID matching the host." >&2
    exit 1
  fi
fi
for mount_dir in "$SMOKE_TMP_DIR/data" "$SMOKE_TMP_DIR/music" "$SMOKE_TMP_DIR/staging"; do
  [[ "$(stat -c '%u:%g' "$mount_dir")" == "$APP_UID:$APP_GID" ]]
done

HOST_PORT="$(python3 - <<'PY'
import socket
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    print(sock.getsockname()[1])
PY
)"

export DATA_HOST_DIR="$SMOKE_TMP_DIR/data"
export MUSIC_HOST_DIR="$SMOKE_TMP_DIR/music"
export STAGING_HOST_DIR="$SMOKE_TMP_DIR/staging"
export PUID="$APP_UID"
export PGID="$APP_GID"
export APP_PORT="127.0.0.1:$HOST_PORT"
export IMAGE_TAG="$SMOKE_IMAGE_TAG"
export VCS_REF="$REVISION"
export KEX41_SMOKE_SECRET_KEY="$(openssl rand -hex 32)"
BASE_URL="http://127.0.0.1:$HOST_PORT"

cat > "$OVERRIDE_FILE" <<'YAML'
services:
  music-service:
    environment:
      SECRET_KEY: "${KEX41_SMOKE_SECRET_KEY}"
      SESSION_COOKIE_SECURE: "false"
YAML

docker tag "$IMAGE" "music-service:$SMOKE_IMAGE_TAG"
compose config --quiet

# Generate a disposable admin hash with the repository's own tool so the
# plaintext/hash pair cannot drift. Prefer host Go; fall back to the pinned
# builder image if the runner has no Go executable.
ADMIN_TEST_PASSWORD="kex41-smoke-admin-password"
if command -v go >/dev/null 2>&1; then
  BOOTSTRAP_HASH="$(printf '%s\n' "$ADMIN_TEST_PASSWORD" | GOTOOLCHAIN=auto GOFLAGS=-mod=readonly go run ./cmd/passwordhash)"
else
  BOOTSTRAP_HASH="$(printf '%s\n' "$ADMIN_TEST_PASSWORD" | docker run --rm -i \
    -e GOFLAGS=-mod=readonly \
    -v "$ROOT_DIR/go.mod:/src/go.mod:ro" \
    -v "$ROOT_DIR/go.sum:/src/go.sum:ro" \
    -v "$ROOT_DIR/cmd/passwordhash:/src/cmd/passwordhash:ro" \
    -v "$ROOT_DIR/internal/core/auth:/src/internal/core/auth:ro" \
    -w /src \
    golang:1.26.0-bookworm@sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c go run ./cmd/passwordhash)"
fi
if [[ ${#BOOTSTRAP_HASH} -ne 80 || "$BOOTSTRAP_HASH" != mm-sha256-bcrypt-v1:* ]]; then
  echo "cmd/passwordhash did not return a valid mm-sha256-bcrypt-v1 password hash." >&2
  exit 1
fi
compose run --rm --no-deps \
  -e "ADMIN_PASSWORD_HASH=$BOOTSTRAP_HASH" \
  --entrypoint /usr/local/bin/music-manager \
  music-service bootstrap-admin --email admin@kex41.test
unset BOOTSTRAP_HASH

compose up -d --no-build music-service
CONTAINER_ID="$(compose ps -q music-service)"
if [[ -z "$CONTAINER_ID" ]]; then
  echo "Compose did not create the music-service container." >&2
  compose logs --no-color music-service >&2 || true
  exit 1
fi
RUNTIME_ENV="$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$CONTAINER_ID")"
if grep -q '^ADMIN_PASSWORD_HASH=' <<<"$RUNTIME_ENV"; then
  echo "Bootstrap password hash leaked into the long-running service environment." >&2
  exit 1
fi

wait_healthy() {
  local attempt health running
  for attempt in {1..60}; do
    running="$(docker inspect --format '{{.State.Running}}' "$CONTAINER_ID" 2>/dev/null || true)"
    if [[ "$running" != "true" ]]; then
      compose logs --no-color music-service >&2 || true
      echo "music-service exited before becoming healthy." >&2
      return 1
    fi
    health="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$CONTAINER_ID" 2>/dev/null || true)"
    if [[ "$health" == "healthy" ]]; then
      curl -fsS "$BASE_URL/api/health" -o "$SMOKE_TMP_DIR/health.json"
      grep -Fq '"status":"ok"' "$SMOKE_TMP_DIR/health.json"
      printf 'PASS real Compose startup and /api/health\n'
      return 0
    fi
    sleep 2
  done
  compose logs --no-color music-service >&2 || true
  echo "Timed out waiting for Docker healthcheck." >&2
  return 1
}

assert_json_field() {
  python3 - "$1" "$2" "$3" <<'PY'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as stream:
    value = json.load(stream)
for part in sys.argv[2].split("."):
    value = value[part]
actual = str(value).lower() if isinstance(value, bool) else str(value)
if actual != sys.argv[3]:
    raise SystemExit(f"{sys.argv[2]}={actual!r}, expected {sys.argv[3]!r}")
PY
}

wait_healthy

# Exercise yt-dlp and Deno in the actual Compose runtime without external URLs.
compose exec -T -e TMPDIR=/yt-dlp-tmp music-service yt-dlp --ignore-config --list-extractors > "$SMOKE_TMP_DIR/yt-dlp-extractors.txt"
grep -Fxqi "generic" "$SMOKE_TMP_DIR/yt-dlp-extractors.txt"
deno_output="$(compose exec -T music-service deno eval 'console.log("KEX41_DENO_OK")')"
grep -Fq "KEX41_DENO_OK" <<<"$deno_output"
printf 'PASS yt-dlp extractor loading and Deno runtime\n'

# Embedded React root, hashed JS/CSS assets and SPA deep links.
curl -fsS "$BASE_URL/" -o "$SMOKE_TMP_DIR/index.html"
JS_ASSET="$(grep -oE 'src="[^"]+\.js"' "$SMOKE_TMP_DIR/index.html" | head -n 1 | cut -d '"' -f 2)"
CSS_ASSET="$(grep -oE 'href="[^"]+\.css"' "$SMOKE_TMP_DIR/index.html" | head -n 1 | cut -d '"' -f 2)"
if [[ -z "$JS_ASSET" || -z "$CSS_ASSET" ]]; then
  echo "Embedded React index does not reference both JS and CSS assets." >&2
  exit 1
fi
[[ "$JS_ASSET" == /* ]] || JS_ASSET="/$JS_ASSET"
[[ "$CSS_ASSET" == /* ]] || CSS_ASSET="/$CSS_ASSET"
curl -fsS "$BASE_URL$JS_ASSET" -o "$SMOKE_TMP_DIR/app.js"
curl -fsS "$BASE_URL$CSS_ASSET" -o "$SMOKE_TMP_DIR/app.css"
test -s "$SMOKE_TMP_DIR/app.js"
test -s "$SMOKE_TMP_DIR/app.css"
curl -fsS "$BASE_URL/library" -o "$SMOKE_TMP_DIR/deep-link.html"
grep -Fq "$JS_ASSET" "$SMOKE_TMP_DIR/deep-link.html"
curl -fsS -H 'Accept: text/html' "$BASE_URL/downloads" -o "$SMOKE_TMP_DIR/downloads.html"
grep -Fq "$JS_ASSET" "$SMOKE_TMP_DIR/downloads.html"
printf 'PASS embedded React assets and deep links\n'

curl -fsS "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/anonymous.json"
assert_json_field "$SMOKE_TMP_DIR/anonymous.json" authenticated false

ADMIN_COOKIE_JAR="$SMOKE_TMP_DIR/admin.cookies"
USER_COOKIE_JAR="$SMOKE_TMP_DIR/user.cookies"
curl -fsS -c "$ADMIN_COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  --data "{\"email\":\"admin@kex41.test\",\"password\":\"$ADMIN_TEST_PASSWORD\"}" \
  "$BASE_URL/api/auth/login" -o "$SMOKE_TMP_DIR/admin-login.json"
assert_json_field "$SMOKE_TMP_DIR/admin-login.json" user.role admin
printf 'PASS bootstrap admin login\n'

curl -fsS -c "$USER_COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  --data '{"email":"user@kex41.test","password":"kex41-smoke-password"}' \
  "$BASE_URL/api/auth/register" -o "$SMOKE_TMP_DIR/user-register.json"
assert_json_field "$SMOKE_TMP_DIR/user-register.json" user.role user

DUPLICATE_STATUS="$(curl -sS -o "$SMOKE_TMP_DIR/duplicate.json" -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  --data '{"email":"user@kex41.test","password":"kex41-smoke-password"}' \
  "$BASE_URL/api/auth/register")"
[[ "$DUPLICATE_STATUS" == "409" ]]

curl -fsS -b "$USER_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/user-me.json"
assert_json_field "$SMOKE_TMP_DIR/user-me.json" authenticated true
assert_json_field "$SMOKE_TMP_DIR/user-me.json" email user@kex41.test
assert_json_field "$SMOKE_TMP_DIR/user-me.json" role user
curl -fsS -b "$ADMIN_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/admin-me.json"
assert_json_field "$SMOKE_TMP_DIR/admin-me.json" role admin

USER_RENAME_STATUS="$(curl -sS -o "$SMOKE_TMP_DIR/user-rbac.json" -w '%{http_code}' \
  -b "$USER_COOKIE_JAR" -X POST \
  -H 'Content-Type: application/json' \
  --data '{"oldPath":"not-present.mp3","newPath":"not-present-renamed.mp3"}' \
  "$BASE_URL/api/files/rename")"
[[ "$USER_RENAME_STATUS" == "403" ]]
curl -fsS -b "$USER_COOKIE_JAR" "$BASE_URL/api/files" -o "$SMOKE_TMP_DIR/user-library.json"
printf 'PASS account bootstrap, registration, login, shared library access and RBAC\n'

# Generate a real synthetic MP3 inside the mounted library, then rename it
# through the production FileManager API. No user media or external network.
compose exec -T music-service ffmpeg -nostdin -hide_banner -loglevel error \
  -f lavfi -i 'sine=frequency=440:duration=1' \
  -codec:a libmp3lame -b:a 320k -ar 44100 -y \
  /music/kex41-smoke-original.mp3
PROBE="$(compose exec -T music-service ffprobe -v error \
  -show_entries stream=bit_rate,sample_rate -of default=noprint_wrappers=1 \
  /music/kex41-smoke-original.mp3)"
grep -Fq 'sample_rate=44100' <<<"$PROBE"
grep -Fq 'bit_rate=320000' <<<"$PROBE"

# Perform a deterministic local-file transfer through yt-dlp. This exercises
# the real binary, executable PyInstaller temp mount and staging cleanup without
# depending on an external provider or user media.
YTDLP_OUTPUT="/tmp_downloads/kex41-ytdlp-download.%(ext)s"
compose exec -T -e TMPDIR=/yt-dlp-tmp music-service \
  yt-dlp --ignore-config --no-cache-dir --enable-file-urls --no-progress \
  -o "$YTDLP_OUTPUT" "file:///music/kex41-smoke-original.mp3" \
  > "$SMOKE_TMP_DIR/yt-dlp-download.log" 2>&1
test -s "$SMOKE_TMP_DIR/staging/kex41-ytdlp-download.mp3"
YTDLP_PROBE="$(compose exec -T music-service ffprobe -v error \
  -show_entries stream=sample_rate -of default=noprint_wrappers=1 \
  /tmp_downloads/kex41-ytdlp-download.mp3)"
grep -Fq 'sample_rate=44100' <<<"$YTDLP_PROBE"
compose exec -T music-service sh -ec '
  test -z "$(find /yt-dlp-tmp -mindepth 1 -maxdepth 1 -print -quit)"
  test -z "$(find /tmp_downloads -maxdepth 1 \( -name "*.part" -o -name "*.ytdl" \) -print -quit)"
  rm -f /tmp_downloads/kex41-ytdlp-download.mp3
'
printf 'PASS yt-dlp local file download, staging output and temporary cleanup\n'

curl -fsS -b "$ADMIN_COOKIE_JAR" "$BASE_URL/api/files" -o "$SMOKE_TMP_DIR/library-before-rename.json"
grep -Fq 'kex41-smoke-original.mp3' "$SMOKE_TMP_DIR/library-before-rename.json"

curl -fsS -b "$ADMIN_COOKIE_JAR" -X POST \
  -H 'Content-Type: application/json' \
  --data '{"oldPath":"kex41-smoke-original.mp3","newPath":"kex41-smoke-renamed.mp3"}' \
  "$BASE_URL/api/files/rename" -o "$SMOKE_TMP_DIR/rename.json"
assert_json_field "$SMOKE_TMP_DIR/rename.json" success true
test ! -e "$SMOKE_TMP_DIR/music/kex41-smoke-original.mp3"
test -s "$SMOKE_TMP_DIR/music/kex41-smoke-renamed.mp3"

APP_RUNTIME_UID="$(compose exec -T music-service id -u | tr -d '\r')"
APP_RUNTIME_GID="$(compose exec -T music-service id -g | tr -d '\r')"
[[ "$APP_RUNTIME_UID" == "$APP_UID" && "$APP_RUNTIME_GID" == "$APP_GID" ]]
FILE_OWNER="$(stat -c '%u:%g' "$SMOKE_TMP_DIR/music/kex41-smoke-renamed.mp3")"
[[ "$FILE_OWNER" == "$APP_UID:$APP_GID" ]]

compose exec -T music-service sh -ec 'printf "staging-persisted\n" > /tmp_downloads/kex41-staging-marker'
test -s "$SMOKE_TMP_DIR/staging/kex41-staging-marker"

USER_DELETE_STATUS="$(curl -sS -o "$SMOKE_TMP_DIR/user-delete.json" -w '%{http_code}' \
  -b "$USER_COOKIE_JAR" -X DELETE \
  "$BASE_URL/api/files?path=kex41-smoke-renamed.mp3&library_files=true")"
[[ "$USER_DELETE_STATUS" == "403" ]]

TRAVERSAL_STATUS="$(curl -sS -o "$SMOKE_TMP_DIR/traversal.json" -w '%{http_code}' \
  -b "$ADMIN_COOKIE_JAR" -G --data-urlencode 'path=../etc' "$BASE_URL/api/files")"
[[ "$TRAVERSAL_STATUS" == "403" ]]
test -s "$SMOKE_TMP_DIR/data/library.db"
printf 'PASS SafeFS media listing/rename, admin-only delete, staging write and UID/GID\n'

# Stop the app before an offline SQLite snapshot. Reuse the same DB and secret.
compose stop --timeout 30 music-service
CONTAINER_ID="$(compose ps -aq music-service)"
EXIT_CODE="$(docker inspect --format '{{.State.ExitCode}}' "$CONTAINER_ID")"
[[ "$EXIT_CODE" == "0" ]]
STOP_LOGS="$(compose logs --no-color music-service 2>&1)"
grep -Fq 'Shutting down gracefully' <<<"$STOP_LOGS"
grep -Fq 'Server stopped.' <<<"$STOP_LOGS"

compose run --rm --no-deps \
  --entrypoint /usr/local/bin/music-manager \
  music-service --prepare-sqlite-snapshot /data/library.db
test -s "$SMOKE_TMP_DIR/data/library.db"

compose up -d --no-build music-service
CONTAINER_ID="$(compose ps -q music-service)"
wait_healthy
curl -fsS -b "$USER_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/user-after-restart.json"
assert_json_field "$SMOKE_TMP_DIR/user-after-restart.json" role user
curl -fsS -b "$ADMIN_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/admin-after-restart.json"
assert_json_field "$SMOKE_TMP_DIR/admin-after-restart.json" role admin

compose up -d --no-build --force-recreate music-service
CONTAINER_ID="$(compose ps -q music-service)"
wait_healthy
curl -fsS -b "$USER_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/user-after-recreate.json"
assert_json_field "$SMOKE_TMP_DIR/user-after-recreate.json" email user@kex41.test
curl -fsS -b "$ADMIN_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/admin-after-recreate.json"
assert_json_field "$SMOKE_TMP_DIR/admin-after-recreate.json" role admin

# Re-authenticate after recreate to prove persisted password hashes as well as
# the user rows and session-cookie validation.
curl -fsS -c "$SMOKE_TMP_DIR/user-after-recreate.cookies" \
  -H 'Content-Type: application/json' \
  --data '{"email":"user@kex41.test","password":"kex41-smoke-password"}' \
  "$BASE_URL/api/auth/login" -o "$SMOKE_TMP_DIR/user-after-recreate-login.json"
assert_json_field "$SMOKE_TMP_DIR/user-after-recreate-login.json" user.role user
curl -fsS -c "$SMOKE_TMP_DIR/admin-after-recreate.cookies" \
  -H 'Content-Type: application/json' \
  --data "{\"email\":\"admin@kex41.test\",\"password\":\"$ADMIN_TEST_PASSWORD\"}" \
  "$BASE_URL/api/auth/login" -o "$SMOKE_TMP_DIR/admin-after-recreate-login.json"
assert_json_field "$SMOKE_TMP_DIR/admin-after-recreate-login.json" user.role admin
printf 'PASS administrator re-login after recreate\n'
unset ADMIN_TEST_PASSWORD

test -s "$SMOKE_TMP_DIR/music/kex41-smoke-renamed.mp3"
test -s "$SMOKE_TMP_DIR/staging/kex41-staging-marker"

curl -fsS -b "$ADMIN_COOKIE_JAR" -X DELETE \
  "$BASE_URL/api/files?path=kex41-smoke-renamed.mp3&library_files=true" \
  -o "$SMOKE_TMP_DIR/admin-delete.json"
test ! -e "$SMOKE_TMP_DIR/music/kex41-smoke-renamed.mp3"
printf 'PASS SQLite account/session persistence and media/staging persistence after restart/recreate\n'

compose down --remove-orphans
test -s "$SMOKE_TMP_DIR/data/library.db"
test -s "$SMOKE_TMP_DIR/staging/kex41-staging-marker"
compose up -d --no-build music-service
CONTAINER_ID="$(compose ps -q music-service)"
wait_healthy
curl -fsS -b "$ADMIN_COOKIE_JAR" "$BASE_URL/api/auth/me" -o "$SMOKE_TMP_DIR/admin-after-down.json"
assert_json_field "$SMOKE_TMP_DIR/admin-after-down.json" role admin
printf 'PASS SQLite, sessions and staging persistence after Compose down/up\n'

# A second SIGTERM verifies the recreated container also exits cleanly.
compose stop --timeout 30 music-service
CONTAINER_ID="$(compose ps -aq music-service)"
EXIT_CODE="$(docker inspect --format '{{.State.ExitCode}}' "$CONTAINER_ID")"
[[ "$EXIT_CODE" == "0" ]]
STOP_LOGS="$(compose logs --no-color music-service 2>&1)"
grep -Fq 'Shutting down gracefully' <<<"$STOP_LOGS"
grep -Fq 'Server stopped.' <<<"$STOP_LOGS"
[[ "$(docker inspect --format '{{.State.Running}}' "$CONTAINER_ID")" == "false" ]]
printf 'PASS SIGTERM, HTTP graceful shutdown and clean container exit\n'
printf 'Docker Compose application runtime acceptance: PASS\n'
