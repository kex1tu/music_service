#!/usr/bin/env bash
# Deploy a build (including embedded UI), preserving remote source trees.
# Usage: ./scripts/deploy.sh all|nl_music|server2 [--prebuilt SHA256] [--admin-email EMAIL] [--reset-database]
set -euo pipefail
TARGET="${1:-}"
usage() {
    echo 'Usage: ./scripts/deploy.sh all|nl_music|server2 [--prebuilt SHA256] [--admin-email EMAIL] [--reset-database]' >&2
    exit 2
}
case "$TARGET" in all|nl_music|server2) ;; *) usage ;; esac
EXPECTED_SHA=""
ADMIN_EMAIL=""
RESET_DATABASE=0
shift
while (( $# )); do
    case "$1" in
        --reset-database)
            [[ "$RESET_DATABASE" == 0 ]] || usage
            RESET_DATABASE=1
            shift
            ;;
        --prebuilt|--admin-email)
            (( $# >= 2 )) || usage
            case "$1" in
                --prebuilt)
                    [[ -z "$EXPECTED_SHA" && "$2" =~ ^[0-9a-f]{64}$ ]] || usage
                    EXPECTED_SHA="$2"
                    ;;
                --admin-email)
                    [[ -z "$ADMIN_EMAIL" && "$2" =~ ^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$ ]] || usage
                    ADMIN_EMAIL="$2"
                    ;;
            esac
            shift 2
            ;;
        *) usage ;;
    esac
done
[[ "$RESET_DATABASE" == 0 || -n "$ADMIN_EMAIL" ]] || usage
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_PATH="$ROOT_DIR/bin/music-manager"
if [[ -n "$EXPECTED_SHA" ]]; then
    if [[ ! -f "$BIN_PATH" || "$(sha256sum "$BIN_PATH" | cut -d ' ' -f1)" != "$EXPECTED_SHA" ]]; then
        echo "Prebuilt binary is missing or has the wrong SHA256: $BIN_PATH" >&2
        exit 1
    fi
fi
DEPLOY_ID="$(date -u +%Y%m%dT%H%M%SZ)-$$"
SSH_OPTS=(-o BatchMode=yes -o StrictHostKeyChecking=accept-new -o ConnectTimeout=10 -o ServerAliveInterval=10 -o ServerAliveCountMax=3)
if [[ -f "$HOME/.ssh/music_deploy_key" ]]; then
    SSH_OPTS+=(-i "$HOME/.ssh/music_deploy_key")
elif [[ -f "$HOME/.ssh/id_ed25519" ]]; then
    SSH_OPTS+=(-i "$HOME/.ssh/id_ed25519")
fi
select_server() {
    SERVER_ID="$1"
    case "$SERVER_ID" in
        nl_music) SERVER_HOST=194.76.168.20; APP_DIR=/opt/music-manager; PUBLIC_URL=https://musicdownloader.verymad.net ;;
        server2) SERVER_HOST=13.143.193.207; APP_DIR=/root/music_service; PUBLIC_URL=https://mymusicdownload.verymad.net ;;
    esac
}
remote_run() {
    # SSH flattens command arguments, so an empty email would shift the reset flag into $5.
    ssh "${SSH_OPTS[@]}" -p 56924 "root@$SERVER_HOST" bash -s -- "$1" "$APP_DIR" "$DEPLOY_ID" "${BIN_SHA:-preflight}" "${ADMIN_EMAIL:--}" "$RESET_DATABASE" <<'REMOTE'
set -euo pipefail
mode="$1"; app_dir="$2"; deploy_id="$3"; expected_sha="$4"; admin_email="${5:-}"; reset_database="${6:-0}"
[[ "$admin_email" != - ]] || admin_email=""
[[ "$reset_database" == 0 || "$reset_database" == 1 ]] || exit 2
[[ "$reset_database" == 0 || -n "$admin_email" ]] || exit 2
service=music-manager.service
bin="$app_dir/bin/music-manager"
staged="$bin.new.$deploy_id"
backup="$bin.bak.$deploy_id"
db_backup="$bin.db.bak.$deploy_id"
db_guard="$bin.deploy-db"
db_guard_owner="$db_guard.$deploy_id"
cd "$app_dir"
[[ "$(systemctl show "$service" -p WorkingDirectory --value)" == "$app_dir" ]]
[[ -f "$bin" ]]
runtime_config() {
    local key value config_host='' config_port=''
    pid="$(systemctl show "$service" -p MainPID --value)"
    [[ "$pid" =~ ^[1-9][0-9]*$ ]] || return 1
    [[ "$(readlink "/proc/$pid/exe")" == "$bin" ]] || return 1
    # Read only the settings needed by health checks.
    while IFS='=' read -r -d '' key value; do
        case "$key" in HOST) config_host="$value" ;; PORT) config_port="$value" ;; esac
    done < "/proc/$pid/environ"
    if [[ -f .env ]]; then
        while IFS='=' read -r key value; do
            value="${value%$'\r'}"; value="${value#\"}"; value="${value%\"}"
            value="${value#\'}"; value="${value%\'}"
            case "$key" in
                HOST) [[ -n "$config_host" ]] || config_host="$value" ;;
                PORT) [[ -n "$config_port" ]] || config_port="$value" ;;
            esac
        done < .env
    fi
    config_host="${config_host:-127.0.0.1}"; config_port="${config_port:-8010}"
    [[ "$config_port" =~ ^[0-9]+$ ]] && (( config_port > 0 && config_port < 65536 )) || return 1
    case "$config_host" in 0.0.0.0) config_host=127.0.0.1 ;; ::) config_host='[::1]' ;; *:*) config_host="[$config_host]" ;; esac
    local_url="http://$config_host:$config_port"
    echo "Service=$service app=$app_dir local=$local_url"
}
find_running_database() {
    local fd path
    database_path=''
    for fd in "/proc/$pid/fd/"*; do
        [[ -f "$fd" ]] || continue
        IFS= read -r -d '' path < <(readlink -z -- "$fd") || continue
        [[ "$path" = /* && "$path" -ef "$fd" ]] || continue
        head -c 16 -- "$fd" | cmp -s - <(printf 'SQLite format 3\0') || continue
        if [[ -n "$database_path" && ! "$database_path" -ef "$fd" ]]; then
            echo 'The running service has more than one SQLite database open.' >&2
            return 1
        fi
        database_path="$path"
    done
    if [[ -z "$database_path" ]]; then
        echo 'Could not identify the SQLite database opened by the running service.' >&2
        return 1
    fi
}
prepare_database() {
    local journal
    "$1" --prepare-sqlite-snapshot "$2" || return
    for journal in "$2-wal" "$2-shm" "$2-journal"; do
        if [[ -e "$journal" || -L "$journal" ]]; then
            echo "SQLite journal still exists: $journal" >&2
            return 1
        fi
    done
}
bootstrap_context() {
    local service_user service_group key value
    service_user="$(systemctl show "$service" -p User --value)"
    service_group="$(systemctl show "$service" -p Group --value)"
    bootstrap=(runuser -u "${service_user:-root}")
    [[ -z "$service_group" ]] || bootstrap+=(-g "$service_group")
    bootstrap+=(--)
    "${bootstrap[@]}" test -r .env
    bootstrap_secret_key=''
    bootstrap_admin_hash=''
    while IFS='=' read -r -d '' key value; do
        case "$key" in
            SECRET_KEY) bootstrap_secret_key="$value" ;;
            ADMIN_PASSWORD_HASH) bootstrap_admin_hash="$value" ;;
        esac
    done < "/proc/$pid/environ"
    if (( ${#bootstrap_secret_key} < 32 )) ||
        [[ ! "$bootstrap_admin_hash" =~ ^mm-sha256-bcrypt-v1:\$2[aby]\$[0-9]{2}\$[./A-Za-z0-9]{53}$ ]]; then
        echo 'Running service does not provide a valid bootstrap secret key and mm-sha256-bcrypt-v1 password hash.' >&2
        return 1
    fi
}
release_database_guard() {
    if [[ "$db_guard" -ef "$db_guard_owner" ]]; then
        rm -f -- "$db_guard"
    fi
    rm -f -- "$db_guard_owner"
}
wait_for_health() {
    # SQLite and filesystem initialization on nl_music can take over a minute.
    local deadline=$((SECONDS + 180))
    while (( SECONDS < deadline )); do
        if systemctl is-active --quiet "$service" && runtime_config && curl --noproxy '*' --fail --silent --show-error --max-time 5 "$local_url/api/health"; then
            echo; return 0
        fi
        sleep 2
    done
    echo "Service did not become healthy within 180 seconds: $service ($app_dir)" >&2
    return 1
}
case "$mode" in
    preflight)
        systemctl is-active --quiet "$service"
        runtime_config
        find_running_database
        if [[ -n "$admin_email" ]]; then bootstrap_context; fi
        curl --noproxy '*' --fail --silent --show-error --max-time 5 "$local_url/api/health"
        echo
        ;;
    install)
        [[ -f "$staged" ]]
        [[ "$(sha256sum "$staged" | cut -d ' ' -f1)" == "$expected_sha" ]]
        runtime_config
        find_running_database
        if [[ -n "$admin_email" ]]; then bootstrap_context; fi
        chmod 755 "$staged"
        printf '%s\0' "$database_path" > "$db_guard_owner"
        chmod 644 "$db_guard_owner"
        ln -- "$db_guard_owner" "$db_guard"
        systemctl stop "$service"
        prepare_database "$staged" "$database_path"
        install -d -m 700 "$db_backup"
        cp -p -- "$database_path" "$db_backup/database"
        printf '%s\0' "$database_path" > "$db_backup/path"
        cp -p "$bin" "$backup"
        sync -- "$db_backup/database" "$db_backup/path" "$db_backup" "$backup" "$(dirname "$backup")"
        chown --reference="$bin" "$staged"
        mv -f "$staged" "$bin"
        if [[ "$reset_database" == 1 ]]; then
            [[ -n "$admin_email" && -f "$database_path" ]]
            # Replace only the exact SQLite database file after the new binary
            # is installed. Music and staging directories are never traversed.
            rm -- "$database_path"
            sync -- "$(dirname "$database_path")"
            echo "SQLite database reset; previous database backup=$db_backup"
        fi
        if [[ -n "$admin_email" ]]; then
            SECRET_KEY="$bootstrap_secret_key" ADMIN_PASSWORD_HASH="$bootstrap_admin_hash" \
                DATABASE_PATH="$database_path" "${bootstrap[@]}" "$bin" bootstrap-admin --email "$admin_email"
            [[ -s "$database_path" ]]
        fi
        systemctl restart "$service"
        wait_for_health
        pid="$(systemctl show "$service" -p MainPID --value)"
        [[ "$(sha256sum "/proc/$pid/exe" | cut -d ' ' -f1)" == "$expected_sha" ]]
        page="$(curl --noproxy '*' --fail --silent --show-error --max-time 10 "$local_url/")"
        [[ "$page" == *'id="root"'* ]]
        asset="$(printf '%s' "$page" | grep -oE '/music-assets/[^" ]+\.js' | head -n 1)"
        css_asset="$(printf '%s' "$page" | grep -oE '/music-assets/[^" ]+\.css' | head -n 1)"
        [[ -n "$asset" && -n "$css_asset" ]]
        js_response="$(curl --noproxy '*' --fail --silent --show-error --max-time 10 -o /dev/null -w '%{http_code} %{content_type}' "$local_url$asset")"
        [[ "$js_response" == '200 text/javascript'* || "$js_response" == '200 application/javascript'* ]]
        css_response="$(curl --noproxy '*' --fail --silent --show-error --max-time 10 -o /dev/null -w '%{http_code} %{content_type}' "$local_url$css_asset")"
        [[ "$css_response" == '200 text/css'* ]]
        echo "Installed SHA256=$expected_sha backup=$backup"
        ;;
    rollback)
        if [[ -f "$staged" ]]; then
            # The staged binary still exists, so replacement (and database reset)
            # did not happen. The original database is still in place.
            if [[ -e "$db_guard" && ! "$db_guard" -ef "$db_guard_owner" ]]; then
                echo 'Another deployment owns the database guard.' >&2
                exit 1
            fi
            release_database_guard
            systemctl start "$service"
            wait_for_health
            exit 0
        fi
        [[ -f "$backup" && -f "$db_backup/path" && -f "$db_backup/database" ]]
        IFS= read -r -d '' database_path < "$db_backup/path"
        [[ "$database_path" = /* ]]
        restored_db="$database_path.rollback.$deploy_id"
        restored_bin="$bin.rollback.$deploy_id"
        cp -p -- "$db_backup/database" "$restored_db"
        cp -p -- "$backup" "$restored_bin"
        sync -- "$restored_db" "$restored_bin"

        was_active=0
        if systemctl is-active --quiet "$service"; then was_active=1; fi
        database_replaced=0
        recovery_dir=''
        journals=(-wal -shm -journal)
        rollback_failed() {
            local status="$1"
            trap - ERR
            local suffix
            if [[ -n "$recovery_dir" ]]; then
                if (( database_replaced )); then
                    if [[ -e "$recovery_dir/database" ]]; then
                        mv -fT -- "$recovery_dir/database" "$database_path" || {
                            echo "Could not restore pre-rollback files from $recovery_dir." >&2
                            exit "$status"
                        }
                    else
                        rm -f -- "$database_path" || exit "$status"
                    fi
                fi
                for suffix in "${journals[@]}"; do
                    if [[ -e "$recovery_dir/database$suffix" ]]; then
                        mv -fT -- "$recovery_dir/database$suffix" "$database_path$suffix" || {
                            echo "Could not restore the SQLite journal from $recovery_dir." >&2
                            exit "$status"
                        }
                    fi
                done
            fi
            if (( was_active )); then systemctl start "$service" || true; fi
            exit "$status"
        }
        trap 'rollback_failed $?' ERR
        systemctl stop "$service"
        # Preserve the failed database and its journals without opening it.
        # A broken database or binary must not block restoring a known-good pair.
        recovery_dir="$(mktemp -d -- "$database_path.before-rollback.$deploy_id.XXXXXX")"
        if [[ -e "$database_path" ]]; then
            ln -- "$database_path" "$recovery_dir/database"
        fi
        for suffix in "${journals[@]}"; do
            if [[ -e "$database_path$suffix" ]]; then
                mv -T -- "$database_path$suffix" "$recovery_dir/database$suffix"
            fi
        done
        sync -- "$recovery_dir" "$(dirname "$database_path")"
        mv -fT -- "$restored_db" "$database_path"
        database_replaced=1
        mv -fT -- "$restored_bin" "$bin"
        trap - ERR
        release_database_guard
        systemctl restart "$service"
        wait_for_health
        echo "Rollback completed: $backup. Pre-rollback database preserved at $recovery_dir"
        ;;
    finalize)
        release_database_guard
        ;;
    *) exit 2 ;;
esac
REMOTE
}
public_check() {
    local i page asset css_asset js_response css_response
    for i in {1..15}; do
        echo "Public health attempt $i: $SERVER_ID"
        if curl --fail --silent --show-error --max-time 10 "$PUBLIC_URL/api/health" &&
            page="$(curl --fail --silent --show-error --max-time 10 "$PUBLIC_URL/")" &&
            [[ "$page" == *'id="root"'* ]] &&
            asset="$(printf '%s' "$page" | grep -oE '/music-assets/[^" ]+\.js' | head -n 1)" &&
            css_asset="$(printf '%s' "$page" | grep -oE '/music-assets/[^" ]+\.css' | head -n 1)" &&
            [[ -n "$asset" && -n "$css_asset" ]] &&
            js_response="$(curl --fail --silent --show-error --max-time 10 -o /dev/null -w '%{http_code} %{content_type}' "$PUBLIC_URL$asset")" &&
            [[ "$js_response" == '200 text/javascript'* || "$js_response" == '200 application/javascript'* ]] &&
            css_response="$(curl --fail --silent --show-error --max-time 10 -o /dev/null -w '%{http_code} %{content_type}' "$PUBLIC_URL$css_asset")" &&
            [[ "$css_response" == '200 text/css'* ]]; then
            echo; return 0
        fi
        sleep 2
    done
    return 1
}
servers=("$TARGET")
[[ "$TARGET" != all ]] || servers=(nl_music server2)
echo "Deployment=$DEPLOY_ID target=$TARGET (remote sources preserved)"
# Verify both targets before changing either installation.
for server in "${servers[@]}"; do
    select_server "$server"
    echo "Preflight: $SERVER_ID"
    remote_run preflight
done
if [[ -n "$EXPECTED_SHA" ]]; then
    BIN_SHA="$EXPECTED_SHA"
else
    echo 'Running Go tests...'
    (cd "$ROOT_DIR" && go test -v ./...)
    echo 'Building verified production binary...'
    (cd "$ROOT_DIR" && GOOS=linux GOARCH=amd64 bash scripts/build-production.sh)
    BIN_SHA="$(sha256sum "$BIN_PATH" | cut -d ' ' -f1)"
fi
echo "Build SHA256=$BIN_SHA"
for server in "${servers[@]}"; do
    select_server "$server"
    echo "Deploying: $SERVER_ID"
    scp "${SSH_OPTS[@]}" -P 56924 "$BIN_PATH" "root@$SERVER_HOST:$APP_DIR/bin/music-manager.new.$DEPLOY_ID"
    if ! remote_run install; then
        echo "Installation failed on $SERVER_ID; rolling back and stopping." >&2
        remote_run rollback || { echo "ROLLBACK FAILED on $SERVER_ID; manual attention required." >&2; exit 1; }
        exit 1
    fi
    if ! public_check; then
        echo "Public check failed on $SERVER_ID; rolling back and stopping." >&2
        remote_run rollback || { echo "ROLLBACK FAILED on $SERVER_ID; manual attention required." >&2; exit 1; }
        exit 1
    fi
    remote_run finalize
    echo "SUCCESS: $SERVER_ID $PUBLIC_URL SHA256=$BIN_SHA"
done
echo 'Deployment completed on all requested servers.'
