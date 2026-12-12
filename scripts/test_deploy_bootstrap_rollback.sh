#!/usr/bin/env bash
# Exercise the deployed rollback branch after a failed first-admin bootstrap.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
scratch="$(mktemp -d -- "$root/.deploy-rollback-test.XXXXXX")"
trap 'rm -rf -- "$scratch"' EXIT
sed -n "/<<'REMOTE'/,/^REMOTE$/p" "$root/scripts/deploy.sh" | sed '1d;$d' > "$scratch/remote.sh"

app="$scratch/app"
mkdir -p "$app/bin" "$app/data" "$scratch/mock"
export MOCK_APP="$app"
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
    env) printf 'failed bootstrap migration\n' >> "$MOCK_DB"; exit 42 ;;
    *) exit 2 ;;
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

# Keep the database open as a running service would, so install finds its FD.
(exec 9<"$db"; exec sleep 60) &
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
bash "$scratch/remote.sh" install "$app" "$id" "$expected_sha" admin@example.com
status=$?
set -e
if (( status != 42 )); then
    echo "Expected bootstrap failure exit 42; got $status" >&2
    exit 1
fi
[[ -f "$backup" && -f "$db_backup/database" ]]
[[ ! -e "$staged" ]]
[[ -e "$guard" ]]

bash "$scratch/remote.sh" rollback "$app" "$id" ignored admin@example.com
cmp -s "$bin" "$backup"
cmp -s "$db" "$db_backup/database"
[[ ! -e "$guard" ]]

# A normal deployment omits the optional fifth argument; parsing must survive it.
set +e
bash "$scratch/remote.sh" invalid "$app" "$id" ignored >/dev/null 2>&1
status=$?
set -e
if (( status != 2 )); then
    echo "Expected invalid mode exit 2 without an optional email; got $status" >&2
    exit 1
fi
echo 'Bootstrap failure rollback restored the previous binary and database.'
