#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_PATH="${1:-$ROOT_DIR/bin/music-manager}"
if [[ "$BIN_PATH" != /* ]]; then
  BIN_PATH="$ROOT_DIR/$BIN_PATH"
fi
if [[ ! -x "$BIN_PATH" ]]; then
  echo "production binary is missing or not executable: $BIN_PATH" >&2
  exit 1
fi

TMP_ROOT="$(mktemp -d)"
SERVER_PID=""
PORT="$(python3 - <<'PY'
import socket
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    print(sock.getsockname()[1])
PY
)"
BASE_URL="http://127.0.0.1:$PORT"
ADMIN_PASSWORD="admin_pass"

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill -TERM "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_ROOT"
}
trap cleanup EXIT

ADMIN_PASSWORD_HASH="$(cd "$ROOT_DIR" && printf '%s\n' "$ADMIN_PASSWORD" | go run ./cmd/passwordhash)"

mkdir -p "$TMP_ROOT/music" "$TMP_ROOT/tmp" "$TMP_ROOT/data"

start_server() {
  local log_file="$TMP_ROOT/server.log"
  (
    cd "$TMP_ROOT"
    export HOST="127.0.0.1"
    export PORT
    export MUSIC_DIR="$TMP_ROOT/music"
    export TMP_DIR="$TMP_ROOT/tmp"
    export DATABASE_PATH="$TMP_ROOT/data/library.db"
    export SECRET_KEY="kex16-production-binary-smoke-secret"
    export ADMIN_LOGIN="admin"
    export ADMIN_PASSWORD_HASH
    export SESSION_COOKIE_SECURE="false"
    exec "$BIN_PATH"
  ) >"$log_file" 2>&1 &
  SERVER_PID=$!
}

wait_for_health() {
  local log_file="$TMP_ROOT/server.log"
  for _ in $(seq 1 60); do
    if curl --silent --show-error --fail --max-time 2 "$BASE_URL/api/health" >/dev/null 2>&1; then
      return 0
    fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      cat "$log_file" >&2
      echo "production binary exited before health became ready" >&2
      return 1
    fi
    sleep 0.25
  done
  cat "$log_file" >&2
  echo "production binary did not become healthy" >&2
  return 1
}

(
  cd "$TMP_ROOT"
  export HOST="127.0.0.1"
  export PORT
  export MUSIC_DIR="$TMP_ROOT/music"
  export TMP_DIR="$TMP_ROOT/tmp"
  export DATABASE_PATH="$TMP_ROOT/data/library.db"
  export SECRET_KEY="kex16-production-binary-smoke-secret"
  export ADMIN_PASSWORD_HASH
  export SESSION_COOKIE_SECURE="false"
  "$BIN_PATH" bootstrap-admin --email admin@example.test
)

start_server
wait_for_health

curl --silent --show-error --fail "$BASE_URL/api/health" | grep -q '"status":"ok"'

curl --silent --show-error --fail -H 'Accept: text/html' "$BASE_URL/" >"$TMP_ROOT/root.html"
grep -q 'id="root"' "$TMP_ROOT/root.html"

curl --silent --show-error --fail -H 'Accept: text/html' "$BASE_URL/library/staging" >"$TMP_ROOT/deep-link.html"
grep -q 'id="root"' "$TMP_ROOT/deep-link.html"

curl --silent --show-error --fail -D "$TMP_ROOT/downloads-html.headers" -H 'Accept: text/html' "$BASE_URL/downloads" >"$TMP_ROOT/downloads.html"
grep -q 'id="root"' "$TMP_ROOT/downloads.html"
grep -qi '^Vary:.*Accept' "$TMP_ROOT/downloads-html.headers"

ASSET_PATH="$(grep -oE '/music-assets/[^"]+\.js' "$TMP_ROOT/root.html" | head -n 1 || true)"
if [[ -z "$ASSET_PATH" ]]; then
  echo "React entry bundle was not referenced from the production index" >&2
  exit 1
fi
CSS_PATH="$(grep -oE '/music-assets/[^"]+\.css' "$TMP_ROOT/root.html" | head -n 1 || true)"
[[ -n "$CSS_PATH" ]]
JS_RESPONSE="$(curl --silent --show-error --fail -o /dev/null -w '%{http_code} %{content_type}' "$BASE_URL$ASSET_PATH")"
[[ "$JS_RESPONSE" == '200 text/javascript'* || "$JS_RESPONSE" == '200 application/javascript'* ]]
CSS_RESPONSE="$(curl --silent --show-error --fail -o /dev/null -w '%{http_code} %{content_type}' "$BASE_URL$CSS_PATH")"
[[ "$CSS_RESPONSE" == '200 text/css'* ]]
while IFS= read -r asset; do
  curl --silent --show-error --fail "$BASE_URL$asset" >/dev/null
done < <(grep -oE '/music-assets/[^" ]+\.(js|css)' "$TMP_ROOT/root.html" | sort -u)
test "$(curl --silent --output /dev/null --write-out '%{http_code}' "$BASE_URL/music-assets/missing-kex38.js")" = 404
test "$(curl --silent --output /dev/null --write-out '%{http_code}' "$BASE_URL/api/missing-kex38")" = 404

for removed_path in /assets /assets/old.js /music-assets /music-assets/missing /app/assets/old.js /legacy /legacy/ /legacy/old /static/js/downloader/soundcloud_search.js; do
  status="$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' "$BASE_URL$removed_path")"
  if [[ "$status" != 404 ]]; then
    echo "Removed frontend route $removed_path returned $status instead of 404" >&2
    exit 1
  fi
done
handoff_status="$(curl --silent --show-error --output /dev/null --dump-header "$TMP_ROOT/handoff.headers" --write-out '%{http_code}' "$BASE_URL/?tagEditorJob=all")"
[[ "$handoff_status" == 303 ]]
grep -qi '^Location: /library/staging?all=1' "$TMP_ROOT/handoff.headers"
if grep -Eq 'downloaderComponent\(\)|/static/js/' "$TMP_ROOT/root.html" "$TMP_ROOT/deep-link.html"; then
  echo 'React route includes Legacy frontend assets' >&2
  exit 1
fi

curl --silent --show-error --fail -c "$TMP_ROOT/cookies.txt" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"admin@example.test\",\"password\":\"$ADMIN_PASSWORD\"}" \
  "$BASE_URL/api/auth/login" >"$TMP_ROOT/login.json"
grep -q '"success":true' "$TMP_ROOT/login.json"
curl --silent --show-error --fail -b "$TMP_ROOT/cookies.txt" "$BASE_URL/api/auth/me" | grep -q '"authenticated":true'

curl --silent --show-error --fail -b "$TMP_ROOT/cookies.txt" \
  -D "$TMP_ROOT/downloads-api.headers" \
  -H 'Accept: application/json' \
  "$BASE_URL/downloads" >"$TMP_ROOT/downloads-api.json"
grep -qi '^Content-Type: application/json' "$TMP_ROOT/downloads-api.headers"
grep -qi '^Vary:.*Accept' "$TMP_ROOT/downloads-api.headers"

curl --silent --show-error --fail -b "$TMP_ROOT/cookies.txt" "$BASE_URL/downloads/queue/summary" >/dev/null
curl --silent --show-error --fail -b "$TMP_ROOT/cookies.txt" -c "$TMP_ROOT/cookies.txt" \
  -X POST "$BASE_URL/api/auth/logout" >"$TMP_ROOT/logout.json"
grep -q '"success":true' "$TMP_ROOT/logout.json"
curl --silent --show-error --fail -b "$TMP_ROOT/cookies.txt" "$BASE_URL/api/auth/me" | grep -q '"authenticated":false'

echo "Production binary smoke passed: React routes, assets, API/auth, no Legacy entrypoint."
