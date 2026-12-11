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
HASH_SOURCE="$ROOT_DIR/scripts/.smoke-password-$$.go"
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
  rm -f "$HASH_SOURCE"
  rm -rf "$TMP_ROOT"
}
trap cleanup EXIT

cat > "$HASH_SOURCE" <<'GO'
package main

import (
	"fmt"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	hash, err := bcrypt.GenerateFromPassword([]byte("admin_pass"), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(hash))
}
GO
ADMIN_PASSWORD_HASH="$(cd "$ROOT_DIR" && go run "$HASH_SOURCE")"
rm -f "$HASH_SOURCE"

mkdir -p "$TMP_ROOT/music" "$TMP_ROOT/tmp" "$TMP_ROOT/data"

start_server() {
  local frontend_primary="$1"
  local log_file="$TMP_ROOT/server-$frontend_primary.log"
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
    export FRONTEND_PRIMARY="$frontend_primary"
    exec "$BIN_PATH"
  ) >"$log_file" 2>&1 &
  SERVER_PID=$!
}

wait_for_health() {
  local log_file="$TMP_ROOT/server-$1.log"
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

stop_server() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill -TERM "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  SERVER_PID=""
}

start_server react
wait_for_health react

curl --silent --show-error --fail "$BASE_URL/api/health" | grep -q '"status":"ok"'

curl --silent --show-error --fail -H 'Accept: text/html' "$BASE_URL/" >"$TMP_ROOT/root.html"
grep -q 'id="root"' "$TMP_ROOT/root.html"

curl --silent --show-error --fail -H 'Accept: text/html' "$BASE_URL/library/staging" >"$TMP_ROOT/deep-link.html"
grep -q 'id="root"' "$TMP_ROOT/deep-link.html"

curl --silent --show-error --fail -D "$TMP_ROOT/downloads-html.headers" -H 'Accept: text/html' "$BASE_URL/downloads" >"$TMP_ROOT/downloads.html"
grep -q 'id="root"' "$TMP_ROOT/downloads.html"
grep -qi '^Vary:.*Accept' "$TMP_ROOT/downloads-html.headers"

ASSET_PATH="$(grep -oE '/assets/[^"]+\.js' "$TMP_ROOT/root.html" | head -n 1 || true)"
if [[ -z "$ASSET_PATH" ]]; then
  echo "React entry bundle was not referenced from the production index" >&2
  exit 1
fi
curl --silent --show-error --fail "$BASE_URL$ASSET_PATH" >/dev/null

curl --silent --show-error --fail "$BASE_URL/legacy/" >"$TMP_ROOT/legacy.html"
grep -q 'downloaderComponent()' "$TMP_ROOT/legacy.html"
curl --silent --show-error --fail -H 'Accept: text/html' "$BASE_URL/?tagEditorJob=all" >"$TMP_ROOT/legacy-handoff.html"
grep -q 'downloaderComponent()' "$TMP_ROOT/legacy-handoff.html"

curl --silent --show-error --fail -c "$TMP_ROOT/cookies.txt" \
  -H 'Content-Type: application/json' \
  -d "{\"login\":\"admin\",\"password\":\"$ADMIN_PASSWORD\"}" \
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

stop_server
start_server legacy
wait_for_health legacy

curl --silent --show-error --fail "$BASE_URL/" >"$TMP_ROOT/rollback-root.html"
grep -q 'downloaderComponent()' "$TMP_ROOT/rollback-root.html"
curl --silent --show-error --fail "$BASE_URL/legacy/" >"$TMP_ROOT/rollback-legacy.html"
grep -q 'downloaderComponent()' "$TMP_ROOT/rollback-legacy.html"
curl --silent --show-error --fail "$BASE_URL/app/library" >"$TMP_ROOT/rollback-react-alias.html"
grep -q 'id="root"' "$TMP_ROOT/rollback-react-alias.html"
curl --silent --show-error --fail "$BASE_URL/api/health" | grep -q '"status":"ok"'

echo "Production binary smoke passed: React primary, deep links, Vite assets, API/auth, Legacy handoff and runtime rollback."
