#!/usr/bin/env bash
set -Eeuo pipefail

IMAGE="${1:-music-service:local}"
REVISION="${2:-local}"
METRICS_FILE="${3:-${RUNNER_TEMP:-/tmp}/verification-metrics-docker.json}"
ENV_FILE="${COMPOSE_ENV_FILE:-.env.docker}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ ! -f "$ENV_FILE" ]]; then
  echo "Missing $ENV_FILE. Copy .env.docker.example and configure it first." >&2
  exit 2
fi

SMOKE_TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$SMOKE_TMP_DIR"' EXIT
SENTINEL="KEX41_BUILD_CONTEXT_SECRET_SENTINEL"
STAGE_ROWS=()

run_stage() {
  local name="$1"
  shift
  local started="$SECONDS"
  "$@"
  local elapsed="$((SECONDS - started))"
  if [[ "$name" == "docker-build" && -n "${DOCKER_BUILD_SECONDS:-}" ]]; then
    elapsed="$DOCKER_BUILD_SECONDS"
  fi
  STAGE_ROWS+=("$name|$elapsed")
  printf 'PASS %s (%ss)\n' "$name" "$elapsed"
}

stage_image_metadata() {
  docker image inspect "$IMAGE" >/dev/null
  local revision
  revision="$(docker image inspect --format '{{ index .Config.Labels "org.opencontainers.image.revision" }}' "$IMAGE")"
  test "$revision" = "$REVISION"
}

stage_compose_config() {
  docker compose --env-file "$ENV_FILE" config --quiet
  docker compose --env-file "$ENV_FILE" config --format json > "$SMOKE_TMP_DIR/compose.json"
  python3 -B scripts/test_docker_compose.py "$SMOKE_TMP_DIR/compose.json"
}

stage_runtime_dependencies() {
  docker run --rm --read-only \
    --tmpfs /tmp:rw,noexec,nosuid,nodev,size=256m \
    --tmpfs /yt-dlp-tmp:rw,nosuid,nodev,exec,size=256m,mode=1777 \
    --entrypoint /bin/sh "$IMAGE" -ec '
      set -eu
      test "$(id -u)" -ne 0
      test "$(dpkg-query -W -f=\${Version} ffmpeg)" = "7:7.1.6-0+deb13u1"
      test "$(dpkg-query -W -f=\${Version} curl)" = "8.14.1-2+deb13u7"
      ffmpeg -hide_banner -version
      ffprobe -version
      ffmpeg -hide_banner -encoders 2>&1 | grep -q libmp3lame
      test "$(TMPDIR=/yt-dlp-tmp yt-dlp --version)" = "2026.12.06"
      deno --version | grep -Eq "^deno 2\\.9\\.9([[:space:]]|$)"
      test "$(od -An -tx1 -N4 /usr/local/bin/yt-dlp | tr -d " \\n")" = "7f454c46"
      command -v music-manager >/dev/null
      command -v ffmpeg >/dev/null
      command -v ffprobe >/dev/null
      command -v yt-dlp >/dev/null
      command -v deno >/dev/null
      ! command -v go >/dev/null
      ! command -v node >/dev/null
      ! command -v pnpm >/dev/null
      ! command -v npm >/dev/null
      ! command -v python3 >/dev/null
      test ! -e /usr/local/go
    '
}

stage_non_root_readonly() {
  docker run --rm --read-only \
    --tmpfs /tmp:rw,noexec,nosuid,nodev,size=256m \
    --tmpfs /yt-dlp-tmp:rw,nosuid,nodev,exec,size=256m,mode=1777 \
    --entrypoint /bin/sh "$IMAGE" -ec '
      set -eu
      test "$(id -u)" -ne 0
      touch /tmp/writable-check
      if touch /app/read-only-check 2>/dev/null; then
        echo "image root filesystem unexpectedly writable" >&2
        exit 1
      fi
      test -d /data
      test -d /music
      test -d /tmp_downloads
    '
}

stage_persistent_mounts() {
  local uid gid
  uid="$(id -u)"
  gid="$(id -g)"
  if [[ "$uid" -eq 0 ]]; then
    echo "Persistence smoke must run as a non-root host user." >&2
    return 1
  fi
  mkdir -p "$SMOKE_TMP_DIR/data" "$SMOKE_TMP_DIR/music" "$SMOKE_TMP_DIR/staging"

  docker run --rm --read-only \
    --tmpfs /tmp:rw,noexec,nosuid,nodev,size=256m \
    --tmpfs /yt-dlp-tmp:rw,nosuid,nodev,exec,size=256m,mode=1777 \
    --user "$uid:$gid" \
    --mount "type=bind,src=$SMOKE_TMP_DIR/data,dst=/data" \
    --mount "type=bind,src=$SMOKE_TMP_DIR/music,dst=/music" \
    --mount "type=bind,src=$SMOKE_TMP_DIR/staging,dst=/tmp_downloads" \
    --entrypoint /bin/sh "$IMAGE" -ec '
      set -eu
      printf "persistent-data\\n" > /data/container-marker
      printf "synthetic-music\\n" > /music/synthetic-track.mp3
      printf "staging-state\\n" > /tmp_downloads/staging-marker
    '

  python3 - "$SMOKE_TMP_DIR/data/library.db" <<'PY'
import sqlite3
import sys
with sqlite3.connect(sys.argv[1]) as db:
    db.execute("CREATE TABLE smoke (value TEXT NOT NULL)")
    db.execute("INSERT INTO smoke(value) VALUES ('sqlite-persisted')")
    db.commit()
PY

  docker run --rm --read-only \
    --tmpfs /tmp:rw,noexec,nosuid,nodev,size=256m \
    --tmpfs /yt-dlp-tmp:rw,nosuid,nodev,exec,size=256m,mode=1777 \
    --user "$uid:$gid" \
    --mount "type=bind,src=$SMOKE_TMP_DIR/data,dst=/data" \
    --mount "type=bind,src=$SMOKE_TMP_DIR/music,dst=/music" \
    --mount "type=bind,src=$SMOKE_TMP_DIR/staging,dst=/tmp_downloads" \
    --entrypoint /bin/sh "$IMAGE" -ec '
      set -eu
      test "$(cat /data/container-marker)" = "persistent-data"
      test -s /data/library.db
      test "$(cat /music/synthetic-track.mp3)" = "synthetic-music"
      test "$(cat /tmp_downloads/staging-marker)" = "staging-state"
    '
}

stage_invalid_runtime() {
  local test_dir="$SMOKE_TMP_DIR/invalid-runtime"
  mkdir -p "$test_dir/data" "$test_dir/music" "$test_dir/staging"
  chmod 0555 "$test_dir/music"

  local output="$test_dir/startup.log"
  local test_secret
  test_secret="$(openssl rand -hex 32)"
  local common=(--rm --read-only --user "$(id -u):$(id -g)"
    --tmpfs "/tmp:rw,noexec,nosuid,nodev,size=64m"
    --mount "type=bind,src=$test_dir/data,dst=/data"
    --mount "type=bind,src=$test_dir/music,dst=/music"
    --mount "type=bind,src=$test_dir/staging,dst=/tmp_downloads"
    -e DATABASE_PATH=/data/library.db -e MUSIC_DIR=/music -e TMP_DIR=/tmp_downloads)

  if docker run "${common[@]}" -e SECRET_KEY=invalid "$IMAGE" > "$output" 2>&1; then
    echo "Container accepted an invalid SECRET_KEY." >&2
    return 1
  fi
  grep -Fq 'SECRET_KEY (at least 32 characters) is required' "$output"

  if docker run "${common[@]}" -e "SECRET_KEY=$test_secret" "$IMAGE" > "$output" 2>&1; then
    echo "Container started with a read-only music mount." >&2
    return 1
  fi
  grep -Fq 'MUSIC_DIR' "$output"
  grep -Fq 'недоступен для записи' "$output"

  if docker run --rm \
    --mount "type=bind,src=$test_dir/missing,dst=/music" \
    --entrypoint /bin/true "$IMAGE" > "$output" 2>&1; then
    echo "Docker accepted a missing bind-mount source." >&2
    return 1
  fi
  grep -Fq 'bind source path does not exist' "$output"
}

stage_healthcheck_contract() {
  local user stop_signal healthcheck
  user="$(docker image inspect --format '{{.Config.User}}' "$IMAGE")"
  stop_signal="$(docker image inspect --format '{{.Config.StopSignal}}' "$IMAGE")"
  healthcheck="$(docker image inspect --format '{{json .Config.Healthcheck.Test}}' "$IMAGE")"
  [[ "$user" =~ ^[1-9][0-9]*:[1-9][0-9]*$ ]]
  test "$stop_signal" = "SIGTERM"
  [[ "$healthcheck" == *"/api/health"* ]]
  local size
  size="$(docker image inspect --format '{{.Size}}' "$IMAGE")"
  printf 'Docker image size: %.1f MiB\n' "$(awk "BEGIN { print $size / 1024 / 1024 }")"
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    printf -- '- Docker image size: %.1f MiB\n' "$(awk "BEGIN { print $size / 1024 / 1024 }")" >> "$GITHUB_STEP_SUMMARY"
  fi
}

stage_image_secret_scan() {
  docker save "$IMAGE" -o "$SMOKE_TMP_DIR/image.tar"
  if grep -aFq "$SENTINEL" "$SMOKE_TMP_DIR/image.tar"; then
    echo "Build-context sentinel leaked into an image layer." >&2
    return 1
  fi
  if docker history --no-trunc "$IMAGE" | grep -Fq "$SENTINEL"; then
    echo "Build-context sentinel leaked into image history." >&2
    return 1
  fi
}

run_stage docker-build stage_image_metadata
run_stage compose-config stage_compose_config
run_stage runtime-dependencies stage_runtime_dependencies
run_stage non-root-readonly stage_non_root_readonly
run_stage persistent-mounts stage_persistent_mounts
run_stage invalid-runtime stage_invalid_runtime
run_stage healthcheck-contract stage_healthcheck_contract
run_stage image-secret-scan stage_image_secret_scan
run_stage application-runtime bash scripts/smoke-docker-app.sh "$IMAGE" "$REVISION"

mkdir -p "$(dirname "$METRICS_FILE")"
python3 - "$METRICS_FILE" "$REVISION" "${STAGE_ROWS[@]}" <<'PY'
import json
import os
import sys

path, commit, *rows = sys.argv[1:]
stages = []
for row in rows:
    name, seconds = row.split("|", 1)
    stages.append({"name": name, "status": "PASS", "seconds": int(seconds)})
payload = {
    "schema": 1,
    "group": "docker",
    "mode": os.environ.get("VERIFY_MODE", "full"),
    "commit": commit,
    "errors": [],
    "go": {},
    "playwright": None,
    "stages": stages,
}
with open(path, "w", encoding="utf-8") as stream:
    json.dump(payload, stream, indent=2)
    stream.write("\n")
PY

printf 'Docker infrastructure and application runtime smoke passed.\n'
