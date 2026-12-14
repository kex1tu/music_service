# Docker Compose

Docker — дополнительный способ запуска Music Service. Он сохраняет целевую архитектуру: **один production image, один Go binary, React assets встроены через go:embed**. Отдельных frontend, Nginx, API или SQLite контейнеров нет.

Docker Compose не заменяет systemd/manual deployment, не подключён к текущему Manual Deploy workflow, не публикует image в GHCR и не выполняет production deployment.

> **Runtime acceptance.** Обязательный `Verify & build` запускает настоящий Compose service на изолированных синтетических bind mounts. Smoke проверяет HTTP health, embedded React assets/deep links, bootstrap/register/login/RBAC, SafeFS/FileManager, SQLite и сохранность media/staging после restart/recreate, FFmpeg/ffprobe, Deno, yt-dlp extractor loading и локальную синтетическую `file://` загрузку в staging с очисткой временных файлов. SIGTERM проверяется при пустой очереди загрузок; Go unit test `mediaexec.CommandContext` отдельно подтверждает остановку и reap helper child process при отмене context. Smoke не использует production data, реальные cookies или внешних медиапровайдеров: provider-specific authentication/download и отмена активной внешней загрузки остаются отдельной проверкой. Не передавайте ADMIN_LOGIN и ADMIN_PASSWORD_HASH в постоянный runtime environment: ADMIN_PASSWORD_HASH используется только для одноразового bootstrap. Шаблон [.env.docker.example](../../.env.docker.example) содержит параметры сессии, очереди, радара и явно отключённого по умолчанию облачного аудита. Реальный .env.docker, cookies и секреты исключаются из Git и Docker build context.

## Установка Docker Engine и Compose

Поддерживаемая платформа этого Compose deployment — Linux `amd64`. Для Ubuntu/Debian:

1. Настройте официальный Docker APT repository по инструкции для своей ОС: [Ubuntu](https://docs.docker.com/engine/install/ubuntu/) или [Debian](https://docs.docker.com/engine/install/debian/).

   Если на хосте уже установлены `docker.io`, `containerd`, `runc` или legacy `docker-compose`, сначала сверьтесь с официальным списком конфликтующих пакетов. Не удаляйте пакеты на существующем сервере вслепую.

2. Установите Engine, Buildx и Compose v2 plugin:

       sudo apt-get update
       sudo apt-get install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
       sudo systemctl enable --now docker

3. Проверьте установку:

       sudo docker run --rm hello-world
       docker compose version
       docker buildx version

Не используйте устаревший Compose v1 (`docker-compose`). Если команды Docker выполняются без `sudo`, помните: членство в группе `docker` фактически предоставляет root-equivalent доступ к хосту. Добавляйте туда только доверенных пользователей. Для других Linux-дистрибутивов используйте соответствующую официальную инструкцию Docker.

## Архитектура и версии

- Frontend build: Node.js 24.24.0, pnpm 11.25.0, frozen lockfile.
- Backend build: Go 1.26.0, CGO_ENABLED=0, go build -tags production.
- Runtime base: Debian Trixie Slim.
- FFmpeg/ffprobe: Debian package 7:7.1.6-0+deb13u1, включая libmp3lame.
- curl: Debian package 8.14.1-2+deb13u7, используется для healthcheck.
- yt-dlp: standalone Linux binary 2026.12.06, SHA-256 проверяется при сборке.
- Deno: 2.9.9, SHA-256 проверяется при сборке; нужен для YouTube EJS.
- Runtime не содержит Node.js, npm/pnpm, Go toolchain, Python или исходники.

aria2c не устанавливается: активного вызова torrent transport в текущем коде нет. songrec вызывается только как необязательная интеграция; базовый image его не включает, поэтому Shazam/acoustic recognition недоступен без отдельного расширения runtime. Это не блокирует обычную работу медиатеки и загрузчика.

Сборка рассчитана на linux/amd64. Dockerfile frontend, Node, Go и Debian base images закреплены immutable SHA-256 manifest digests; при обновлении версии обновляйте tag и digest вместе и проверяйте сборку.

## Первоначальная установка

Требуются Docker Engine с BuildKit и Docker Compose v2.

1. Создайте рабочую копию репозитория и перейдите в его корень.
2. Создайте env-файл:

       cp .env.docker.example .env.docker
       openssl rand -hex 32

   Вставьте результат в SECRET_KEY. Не оставляйте пустое значение. Не добавляйте старые ADMIN_* переменные.

3. Выберите UID/GID процесса. Для обычного пользователя:

       id -u
       id -g

   Укажите эти значения в PUID и PGID внутри .env.docker. UID/GID задаются как build args и встраиваются в runtime image, поэтому после их изменения образ нужно пересобрать.

4. Создайте каталоги данных и staging. Например, если PUID/PGID совпадают с текущим пользователем:

       mkdir -p ./data ./music_library ./tmp_downloads

   MUSIC_HOST_DIR может указывать на уже существующую медиатеку. Файлы копировать не нужно. Убедитесь, что выбранный UID/GID имеет необходимые права на чтение, запись, rename и unlink. Не выполняйте рекурсивный chown существующей медиатеки без отдельной проверки.

   > **Сетевой доступ.** `APP_PORT=8010` по умолчанию публикует порт на всех host interfaces. Для доступа только с хоста или через reverse proxy задайте `APP_PORT=127.0.0.1:8010`. Docker-published ports могут обходить обычные UFW rules; не полагайтесь только на UFW и не выставляйте HTTP напрямую в интернет. При TLS termination на reverse proxy задайте `SESSION_COOKIE_SECURE=true`.

5. Проверьте конфигурацию и соберите image:

       docker compose --env-file .env.docker config --quiet
       docker compose --env-file .env.docker build

6. Если таблица users в SQLite ещё пуста (новая установка или база после миграции KEX-40 без первого пользователя), создайте первого администратора **до запуска HTTP-сервера**. Сгенерируйте хеш формата `mm-sha256-bcrypt-v1:` через `cmd/passwordhash`, который читает пароль из stdin. Старый bcrypt-формат без префикса не поддерживается.

   Сначала прочитайте пароль:

   ```bash
   read -r -s -p "Admin password: " ADMIN_PASSWORD
   printf '\n'
   ```

   Выберите ровно один способ генерации hash.

   **Вариант A — Go 1.26.0 на хосте:**

   ```bash
   ADMIN_PASSWORD_HASH="$(printf '%s' "$ADMIN_PASSWORD" | go run ./cmd/passwordhash)"
   ```

   **Вариант B — без Go на хосте (используйте вместо варианта A):**

   ```bash
   ADMIN_PASSWORD_HASH="$(
     printf '%s' "$ADMIN_PASSWORD" | docker run --rm -i \
       -e GOFLAGS=-mod=readonly \
       -v "$PWD/go.mod:/src/go.mod:ro" \
       -v "$PWD/go.sum:/src/go.sum:ro" \
       -v "$PWD/cmd/passwordhash:/src/cmd/passwordhash:ro" \
       -v "$PWD/internal/core/auth:/src/internal/core/auth:ro" \
       -w /src \
       golang:1.26.0-bookworm@sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c \
       go run ./cmd/passwordhash
   )"
   ```

   После выбранного варианта:

   ```bash
   unset ADMIN_PASSWORD
   export ADMIN_PASSWORD_HASH
   docker compose --env-file .env.docker run --rm --no-deps \
     -e ADMIN_PASSWORD_HASH \
     --entrypoint /usr/local/bin/music-manager \
     music-service bootstrap-admin --email admin@example.com
   unset ADMIN_PASSWORD_HASH
   ```

   Не записывайте ADMIN_PASSWORD_HASH в .env.docker: он нужен только одноразовому bootstrap-контейнеру. Если база уже содержит пользователей, bootstrap пропустите — повторный запуск намеренно отклоняется.
7. Запустите сервис и проверьте его состояние:

       docker compose --env-file .env.docker up -d
       docker compose --env-file .env.docker ps
       docker compose --env-file .env.docker logs -f music-service

   Порт по умолчанию — 8010:8010; изменить host port можно через APP_PORT. Проверьте http://127.0.0.1:8010/api/health и React UI.

### Постоянные каталоги

| Host variable | Container path | Назначение |
|---|---|---|
| DATA_HOST_DIR | /data | SQLite database и связанные -wal, -shm, journal |
| MUSIC_HOST_DIR | /music | общая музыкальная библиотека |
| STAGING_HOST_DIR | /tmp_downloads | staging и временные файлы загрузчика |

DATA_HOST_DIR обязательно должен быть на локальной файловой системе. Не размещайте SQLite на NFS/сетевом volume и не запускайте два экземпляра приложения на одной базе. Все SQLite sidecar-файлы находятся в одном mount /data.

Compose использует create_host_path: false: отсутствующий host path приводит к ошибке вместо неявного создания каталога с неожиданным владельцем. Все три каталога должны быть подготовлены заранее.

### Безопасность контейнера

- Приложение работает с непривилегированным UID/GID, по умолчанию 10001:10001.
- Root filesystem read-only; writable paths — только /data, /music, /tmp_downloads и ограниченный tmpfs /tmp.
- Все Linux capabilities удалены, включён no-new-privileges.
- init: true обеспечивает корректное управление дочерними процессами; STOPSIGNAL SIGTERM, stop_grace_period: 30s.
- Healthcheck обращается к /api/health.
- Cookies yt-dlp не входят в image и не попадают в build context.

### Cookies yt-dlp (необязательно)

Если загрузчик должен использовать Netscape-format cookies:

       mkdir -p ./secrets

Создайте ./secrets/yt-dlp-cookies.txt, установите в .env.docker:

       YTDLP_COOKIES_FILE=./secrets/yt-dlp-cookies.txt

Запустите с дополнительным Compose override:

       docker compose --env-file .env.docker \
         -f compose.yaml -f compose.cookies.yaml up -d --build

Override подключает файл read-only. Файл должен быть читаем контейнерному UID/GID (`PUID:PGID`) и не должен быть world-readable: при совпадающем владельце достаточно `chmod 0400`; при несовпадении назначьте владельца/группу runtime UID/GID и сохраните закрытые права. Не помещайте cookies в репозиторий или Docker build context.

## Обновление и откат

Перед обновлением сделайте резервную копию по процедуре ниже. Затем:

       docker compose --env-file .env.docker build --pull
       docker compose --env-file .env.docker up -d --force-recreate
       docker compose --env-file .env.docker ps
       docker compose --env-file .env.docker logs --tail=200 music-service

Образ собирается локально из исходников текущего checkout. Внешний registry не используется.

Для быстрого отката сохраните предыдущий image tag до пересборки:

       docker image tag music-service:local music-service:rollback-previous

При необходимости задайте IMAGE_TAG=rollback-previous в .env.docker и пересоздайте контейнер без сборки:

       docker compose --env-file .env.docker up -d --no-build --force-recreate

Откат image не заменяет восстановление базы и пользовательских файлов из backup. Проверяйте совместимость схемы SQLite между версиями.

## Backup / restore

Backup должен быть согласованным набором из SQLite, медиатеки и staging. Остановите сервис, подготовьте SQLite offline snapshot штатной командой приложения, затем архивируйте все три host-каталога.

Пример (GNU tar, realpath, Python 3 и права на чтение всех файлов):

       set -a
       . ./.env.docker
       set +a

       BACKUP_FILE="/srv/backups/music-service-$(date +%Y%m%d-%H%M%S).tar"
       sudo mkdir -p "$(dirname "$BACKUP_FILE")"

       docker compose --env-file .env.docker stop music-service
       restart_service() {
         docker compose --env-file .env.docker start music-service
       }
       trap restart_service EXIT

       docker compose --env-file .env.docker run --rm --no-deps \
         --entrypoint /usr/local/bin/music-manager \
         music-service --prepare-sqlite-snapshot /data/library.db

       DATA_PATH="$(realpath -e "$DATA_HOST_DIR")"
       MUSIC_PATH="$(realpath -e "$MUSIC_HOST_DIR")"
       STAGING_PATH="$(realpath -e "$STAGING_HOST_DIR")"

       sudo tar --acls --xattrs --numeric-owner -C / -cpf "$BACKUP_FILE" \
         "$(realpath --relative-to=/ "$DATA_PATH")" \
         "$(realpath --relative-to=/ "$MUSIC_PATH")" \
         "$(realpath --relative-to=/ "$STAGING_PATH")"

       restart_service
       trap - EXIT

--prepare-sqlite-snapshot — существующий режим приложения для подготовки offline snapshot. Он выполняется при остановленном основном процессе. Архивируйте весь /data, а не только library.db: это сохраняет любые оставшиеся WAL/SHM/journal файлы. Backup должен находиться вне трёх архивируемых каталогов.

Проверьте архив до удаления исходных данных:

       tar -tf "$BACKUP_FILE" | head

### Восстановление

1. Остановите контейнер.
2. Убедитесь, что backup соответствует текущим DATA_HOST_DIR, MUSIC_HOST_DIR и STAGING_HOST_DIR.
3. При необходимости переместите текущие каталоги в сторону, чтобы сохранить возможность возврата.
4. Восстановите владельцев, ACL и xattrs из архива от root:

       docker compose --env-file .env.docker stop music-service
       sudo tar --acls --xattrs --numeric-owner -C / -xpf "$BACKUP_FILE"
       docker compose --env-file .env.docker up -d

5. Проверьте health, логи, SQLite integrity и доступность файлов.

Если host paths были изменены после создания архива, восстановите данные в соответствующие новые каталоги вручную до запуска приложения.

docker compose down останавливает и удаляет контейнер/сеть, но bind-mounted host data остаются. Не используйте docker compose down -v как обычную команду остановки: она удаляет named volumes, если они присутствуют в конфигурации/override, и может уничтожить данные.

## Troubleshooting

| Симптом | Проверка и действие |
|---|---|
| permission denied в /data, /music или staging | Сверьте PUID/PGID с владельцем host paths; после смены UID/GID пересоберите image. Не используйте chmod 777. |
| SQLITE_BUSY / database is locked | Убедитесь, что работает только один экземпляр приложения и /data расположен на локальной FS; проверьте, не запущен ли одновременно systemd instance на той же базе. |
| Контейнер unhealthy | docker compose logs --tail=200 music-service; проверьте /api/health, env и права каталогов. Если контейнер не стартует, проверьте, что для пустой таблицы users выполнен одноразовый bootstrap-admin; приложение намеренно отказывает в старте без первого администратора. |
| Нет FFmpeg/ffprobe | docker compose exec music-service ffmpeg -version и ffprobe -version; пересоберите image из проверенного Dockerfile. |
| yt-dlp / Deno недоступны | Проверьте yt-dlp --version и deno --version внутри контейнера; версии фиксируются и проверяются при build. |
| Cookies не применяются | Проверьте Netscape format, YTDLP_COOKIES_FILE и запуск с compose.cookies.yaml; mount должен быть read-only. |
| Ошибка bind mount | Убедитесь, что host paths существуют и доступны UID/GID до docker compose up. |
| Обновление не запускается | Сохраните логи и предыдущий image tag; вернитесь к предыдущему tag, затем восстановите backup при несовместимости данных. |

## Сохранение systemd/manual deployment

Docker Compose — отдельный дополнительный путь. Он не меняет music-manager.service, scripts/deploy.sh, .github/workflows/deploy.yml, текущие production hosts или ручную процедуру выпуска. Production не переключается на Docker автоматически.
