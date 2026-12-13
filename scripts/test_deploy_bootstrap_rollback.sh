#!/usr/bin/env bash
# Exercise the deployed rollback branch after a failed first-admin bootstrap.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
scratch="$(mktemp -d -- "$root/.deploy-rollback-test.XXXXXX")"
trap 'rm -rf -- "$scratch"' EXIT
sed -n "/<<'REMOTE'/,/^REMOTE$/p" "$root/scripts/deploy.sh" | sed '1d;$d' > "$scratch/remote.sh"

app="$scratch/app"
music="$app/music_library"
mkdir -p "$app/bin" "$app/data" "$music" "$scratch/mock"
printf 'music must survive database reset\n' > "$music/keep.mp3"
music_hash="$(sha256sum "$music/keep.mp3")"
export MOCK_APP="$app" MOCK_MUSIC="$music"
cat > "$scratch/mock/systemctl" <<'MOCK'
#!/usr/bin/env bash
case "$1" in
    show)
        case "$4" in
            WorkingDirectory) printf '%s\n' "$MOCK_APP" ;;
            MainPID) printf '%s\n' "$MOCK_PID" ;;
            User) printf 'root\n' ;;
            Group) printf '\n' ;;
            *) exit 1 ;;
        esac ;;
    is-active|start|stop|restart) exit 0 ;;
    *) exit 1 ;;
esac
MOCK
cat > "$scratch/mock/readlink" <<'MOCK'
#!/usr/bin/env bash
case "$1" in
    /proc/*/exe) printf '%s\n' "$MOCK_APP/bin/music-manager" ;;
    *) /usr/bin/readlink "$@" ;;
esac
MOCK
cat > "$scratch/mock/curl" <<'MOCK'
#!/usr/bin/env bash
printf '{"status":"ok"}\n'
MOCK
cat > "$scratch/mock/runuser" <<'MOCK'
#!/usr/bin/env bash
while (( $# )); do
    case "$1" in
        -u|-g) shift 2 ;;
        --) shift; break ;;
        *) exit 2 ;;
    esac
done
case "$1" in
    test|grep) "$@" ;;
    *)
        [[ "${SECRET_KEY:-}" == "$MOCK_SECRET_KEY" ]]
        [[ "${ADMIN_PASSWORD_HASH:-}" == "$MOCK_ADMIN_HASH" ]]
        [[ "${DATABASE_PATH:-}" == "$MOCK_DB" ]]
        [[ ! -e "$MOCK_DB" ]] # reset must happen after backup and before bootstrap
        [[ -f "$MOCK_MUSIC/keep.mp3" ]]
        printf 'failed bootstrap migration\n' > "$MOCK_DB"
        exit 42 ;;
esac
MOCK
chmod +x "$scratch/mock/"*
export PATH="$scratch/mock:$PATH"

id=failed-bootstrap
bin="$app/bin/music-manager"
db="$app/data/library.db"
backup="$bin.bak.$id"
db_backup="$bin.db.bak.$id"
guard="$bin.deploy-db"
staged="$bin.new.$id"
cat > "$bin" <<'OLD'
#!/usr/bin/env bash
echo old-binary
OLD
cat > "$staged" <<'NEW'
#!/usr/bin/env bash
exit 0
NEW
chmod +x "$bin" "$staged"
printf 'SQLite format 3\0old database\n' > "$db"
printf 'SECRET_KEY=example\nADMIN_PASSWORD_HASH=example\n' > "$app/.env"
export MOCK_DB="$db"
export MOCK_SECRET_KEY="$(printf '%032d' 0)"
export MOCK_ADMIN_HASH="mm-sha256-bcrypt-v1:$(printf '$2a$12$%053d' 0)"

# Keep the database open as a running service would, so install finds its FD.
(export SECRET_KEY="$MOCK_SECRET_KEY" ADMIN_PASSWORD_HASH="$MOCK_ADMIN_HASH"; exec 9<"$db"; exec sleep 60) &
service_pid=$!
trap 'kill "$service_pid" 2>/dev/null || true; rm -rf -- "$scratch"' EXIT
for attempt in {1..50}; do
    [[ -e "/proc/$service_pid/fd/9" ]] && break
    sleep 0.02
done
[[ -e "/proc/$service_pid/fd/9" ]]
export MOCK_PID="$service_pid"
expected_sha="$(sha256sum "$staged" | cut -d ' ' -f1)"

set +e
bash "$scratch/remote.sh" install "$app" "$id" "$expected_sha" admin@example.com 1
status=$?
set -e
if (( status != 42 )); then
    echo "Expected bootstrap failure exit 42; got $status" >&2
    exit 1
fi
[[ -f "$backup" && -f "$db_backup/database" ]]
[[ ! -e "$staged" ]]
[[ -e "$guard" ]]
[[ -f "$music/keep.mp3" ]]
[[ "$(sha256sum "$music/keep.mp3")" == "$music_hash" ]]

bash "$scratch/remote.sh" rollback "$app" "$id" ignored admin@example.com 1
cmp -s "$bin" "$backup"
cmp -s "$db" "$db_backup/database"
[[ ! -e "$guard" ]]
[[ -f "$music/keep.mp3" ]]
[[ "$(sha256sum "$music/keep.mp3")" == "$music_hash" ]]

# Preflight must reject an incomplete service environment before stopping it.
(exec 9<"$db"; exec sleep 60) &
incomplete_pid=$!
trap 'kill "$service_pid" "$incomplete_pid" 2>/dev/null || true; rm -rf -- "$scratch"' EXIT
for attempt in {1..50}; do
    [[ -e "/proc/$incomplete_pid/fd/9" ]] && break
    sleep 0.02
done
[[ -e "/proc/$incomplete_pid/fd/9" ]]
export MOCK_PID="$incomplete_pid"
set +e
bash "$scratch/remote.sh" preflight "$app" "$id" ignored admin@example.com 1 >/dev/null 2>&1
status=$?
set -e
if (( status == 0 )); then
    echo 'Preflight accepted a missing bootstrap hash' >&2
    exit 1
fi
cmp -s "$bin" "$backup"

# An absent email is encoded as a placeholder across the SSH command boundary.
# A normal preflight must not require the bootstrap hash.
bash "$scratch/remote.sh" preflight "$app" "$id" ignored - 0 > "$scratch/normal-preflight.out"

# A normal deployment must send the placeholder and keep the reset flag in $6.
cat > "$scratch/mock/ssh" <<'MOCK'
#!/usr/bin/env bash
printf '%s\0' "$@" > "$MOCK_SSH_ARGS"
exit 86
MOCK
chmod +x "$scratch/mock/ssh"
export MOCK_SSH_ARGS="$scratch/ssh-args"
set +e
bash "$root/scripts/deploy.sh" server2 >/dev/null 2>&1
status=$?
set -e
[[ "$status" == 86 ]]
mapfile -d '' -t ssh_args < "$MOCK_SSH_ARGS"
(( ${#ssh_args[@]} >= 2 ))
[[ "${ssh_args[${#ssh_args[@]}-2]}" == - ]]
[[ "${ssh_args[${#ssh_args[@]}-1]}" == 0 ]]

# A normal deployment may omit both optional email and reset arguments.
set +e
bash "$scratch/remote.sh" invalid "$app" "$id" ignored >/dev/null 2>&1
status=$?
set -e
if (( status != 2 )); then
    echo "Expected invalid mode exit 2 without an optional email; got $status" >&2
    exit 1
fi
echo 'Bootstrap failure rollback restored the previous binary and database.'

# Public gate must reject the wrong upstream, even if it returns HTTP 200.
sed -n '/^public_check() {$/,/^}$/p' "$root/scripts/deploy.sh" > "$scratch/public-check.sh"
# shellcheck source=/dev/null
source "$scratch/public-check.sh"
cat > "$scratch/mock/curl" <<'MOCK'
#!/usr/bin/env bash
case "${@: -1}" in
    */api/health) printf '{"status":"ok"}\n' ;;
    */) printf '<div id="root"></div><script src="/music-assets/index-test.js"></script><link href="/music-assets/index-test.css">' ;;
    */music-assets/index-test.js) printf '%s' "${MOCK_JS_RESPONSE:-200 text/javascript; charset=utf-8}" ;;
    */music-assets/index-test.css) printf '%s' "${MOCK_CSS_RESPONSE:-200 text/css; charset=utf-8}" ;;
    *) exit 22 ;;
esac
MOCK
chmod +x "$scratch/mock/curl"
sleep() { :; }
PUBLIC_URL=https://example.test
SERVER_ID=mock
public_check >/dev/null
MOCK_JS_RESPONSE='200 text/html' public_check >/dev/null && exit 1
MOCK_CSS_RESPONSE='200 text/html' public_check >/dev/null && exit 1
MOCK_JS_RESPONSE='404 text/javascript' public_check >/dev/null && exit 1
echo 'Public asset gate rejects wrong status and MIME type.'
