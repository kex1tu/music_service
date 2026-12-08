#!/usr/bin/env bash
# Real legacy UI against a fresh server and synthetic media. No production config.
set -euo pipefail
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d)
chmod 0700 "$work"
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf -- "$work"
}
trap cleanup EXIT
mkdir -p "$work/music/Equal" "$work/music/Different" "$work/staging"
make_track() {
  ffmpeg -hide_banner -loglevel error -f lavfi -i "sine=frequency=$2:duration=1" -c:a libmp3lame \
    -metadata artist="Fixture Artist" -metadata album="$3" -metadata title="$4" "$1"
}
make_track "$work/music/Equal/one.mp3" 440 Equal "Equal fixture"
cp "$work/music/Equal/one.mp3" "$work/music/Equal/two.mp3"
printf '[00:00.00]unique fixture lyrics\n' > "$work/music/Equal/two.lrc"
make_track "$work/music/Different/one.mp3" 440 Different "Different fixture"
make_track "$work/music/Different/two.mp3" 660 Different "Different fixture"
printf '[00:00.00]different recording lyrics\n' > "$work/music/Different/two.lrc"
password=$(python3 -c 'import secrets; print(secrets.token_hex(16))')
key=$(python3 -c 'import secrets; print(secrets.token_hex(32))')
hash=$(cd "$repo" && printf '%s' "$password" | go run ./cmd/passwordhash)
port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')
(
  cd "$work"
  exec env -i PATH="$PATH" HOME="$work" HOST=127.0.0.1 PORT="$port" \
    MUSIC_DIR="$work/music" TMP_DIR="$work/staging" DATABASE_PATH="$work/fixture.db" \
    SECRET_KEY="$key" ADMIN_LOGIN=admin ADMIN_PASSWORD_HASH="$hash" \
    "$repo/bin/music-manager"
) >"$work/server.log" 2>&1 &
pid=$!
base="http://127.0.0.1:$port"
ready=false
for _ in {1..100}; do
  if curl --silent --fail "$base/api/health" >/dev/null; then ready=true; break; fi
  if ! kill -0 "$pid" 2>/dev/null; then break; fi
  sleep 0.2
done
if [[ "$ready" != true ]]; then
  tail -n 40 "$work/server.log"
  exit 1
fi
cd "$repo"
LEGACY_BASE_URL="$base" LEGACY_FIXTURE_PASSWORD="$password" LEGACY_FIXTURE_MUSIC="$work/music" \
  pnpm --dir frontend exec playwright test --config legacy-playwright.config.ts --forbid-only
