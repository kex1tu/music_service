# KEX-41 — Docker, Compose и CI-контейнеризация

Статус: active. Linear: https://linear.app/kex1tu/issue/KEX-41. Размер: L (рекомендован; нативное числовое Estimate не меняется без подтверждённого mapping). Ветка: chore/KEX-41-docker-containerization.

## Цель и границы

Добавить воспроизводимый, дополнительный Docker способ поставки Music Service, сохранив неизменной архитектуру приложения: один Go binary с embedded React assets. Не создавать отдельные frontend/API/Nginx/SQLite сервисы.

Не менять business logic, API/OpenAPI, SQLite migrations, auth/RBAC, существующий systemd/manual deployment или production. Не публиковать image в GHCR и не выполнять merge/deploy без отдельного разрешения.

KEX-38 завершена. KEX-40 интегрирована в develop через PR #69; текущий develop на момент синхронизации KEX-41 — 90a3cf50f7892b203e42e1b4a81a8f880c2a4f15.

## Текущая архитектура

- Frontend stage: node:24.24.0-bookworm-slim, pnpm 11.25.0, frozen lockfile, Vite production build в web/dist.
- Backend stage: golang:1.26.0-bookworm, CGO_ENABLED=0, go build -tags production, go:embed verification.
- Runtime: Debian Trixie Slim, без Node.js, pnpm, Go toolchain, Python или исходников.
- Runtime dependencies: FFmpeg/ffprobe Debian 7:7.1.6-0+deb13u1, curl 8.14.1-2+deb13u7, yt-dlp 2026.12.06, Deno 2.9.9; версии и release SHA проверяются при сборке.
- aria2c не устанавливается: активного вызова torrent transport в текущем коде нет. songrec остаётся необязательной интеграцией и не включается в базовый image.
- Один Compose service music-service, linux/amd64, non-root UID/GID, read-only root filesystem, tmpfs /tmp, init, SIGTERM, healthcheck /api/health.

## Persistent data

| Container path | Назначение | Ограничение |
|---|---|---|
| /data | SQLite DB, WAL, SHM, journal | только локальная файловая система; один процесс/instance |
| /music | существующая общая медиатека | подключается без копирования |
| /tmp_downloads | staging и временные файлы | постоянный mount для незавершённых задач |

Host directories создаются заранее; Compose не создаёт их автоматически. UID/GID в .env.docker используются как build args и встраиваются в image. Не решать проблемы bind mounts через 777.

## Интеграция KEX-40 и runtime contract

KEX-41 не меняет config/auth/session/users/roles/migrations/API/downloader ownership/RBAC. KEX-40 уже интегрирована через PR #69. В Docker используется фактический контракт: для пустой базы до запуска HTTP-сервера выполняется одноразовая команда music-manager bootstrap-admin --email ... с bcrypt ADMIN_PASSWORD_HASH, переданным только в environment bootstrap-контейнера. Hash не хранится в .env.docker и не остаётся в runtime environment. Старые ADMIN_LOGIN / ADMIN_PASSWORD_HASH не используются как runtime-настройки.

PR #70 основан на актуальном develop HEAD `90a3cf50f7892b203e42e1b4a81a8f880c2a4f15` и не отстаёт от него; KEX-40 merge commit `1b5d14b041462db843890a5ad6b16ca3905e8661` находится в ancestry. Полный app smoke выполняется через реальный Compose service: bootstrap, health, React assets/deep links, auth register/login/me, user/admin RBAC, SQLite account/password-hash persistence и session-cookie validation после restart/recreate, SafeFS/FileManager list/rename/delete, staging write, FFmpeg/ffprobe, yt-dlp extractor loading и локальная синтетическая file:// загрузка в staging, проверка cleanup `/yt-dlp-tmp`/`.part`, Deno и SIGTERM при пустой очереди. Внешние provider downloads и остановка активной внешней загрузки этим smoke не заявляются как проверенные. Успешная сборка image сама по себе не закрывает критерии; подтверждением служит успешный обязательный CI на актуальном PR HEAD.

## CI и fail-closed gate

Отдельный Docker job выполняется из чистого checkout точного commit SHA. Он создаёт изолированные sentinel-файлы в секретных и пользовательских путях; Dockerfile обязан доказать, что .dockerignore исключил их из build context. После сборки smoke проверяет runtime dependencies, non-root/read-only, persistent mounts/recreate, healthcheck metadata и отсутствие sentinel во всех image layers.

Docker report добавлен в scripts/ci_gate.py и обязателен для агрегирующего Verify & build. Требуемые отчёты и jobs fail closed: failed/cancelled/skipped/missing report не могут дать зелёный gate. Имя существующего required check не меняется. Branch protection не меняется.

## Риски и откат

- SQLite consistency: backup только при остановленном сервисе; подготовить offline snapshot существующим --prepare-sqlite-snapshot, архивировать весь /data вместе с библиотекой и staging.
- Bind mount permissions: UID/GID должны соответствовать владельцу host каталогов; не использовать широкие права.
- Bootstrap contract: не запускать HTTP service на пустой users table; передавать bcrypt hash только одноразовой bootstrap-команде и не сохранять его в runtime env.
- Image update: сохранить предыдущий image tag и backup до обновления; при несовместимости вернуть предыдущий tag и восстановить согласованный backup.
- Systemd: не удалять и не изменять существующие unit, deploy script и workflow.

## Критерии приёмки

- Multi-stage production image собирает React и Go из исходников текущего commit, проверяет embedded assets и не использует локальный dist.
- Runtime содержит только Go binary, embedded React и необходимые runtime dependencies.
- Compose содержит ровно один сервис, три persistent mounts, non-root, read-only rootfs, init, restart policy, healthcheck и безопасный stop grace period.
- Build context и image layers автоматически проверяются на секреты и пользовательские данные.
- Docker build/container infrastructure smoke является обязательной частью Verify & build.
- Документация описывает install/update/backup/restore/troubleshooting и сохранение systemd.
- Полный Compose application/auth smoke проходит на актуальном HEAD: bootstrap, HTTP health, React assets/deep links, API, auth/RBAC, SQLite persistence после recreate, media/staging operations и graceful shutdown.
- Независимое read-only ревью не оставляет открытых P1/P2.
- Отдельный PR подготовлен; merge и production deploy требуют отдельного разрешения.


## Актуализация 2026-12-12

- KEX-40: PR #69 merged; Linear KEX-40 — Done.
- KEX-41: PR #70 остаётся Draft; ветка основана на актуальном develop HEAD `90a3cf50f7892b203e42e1b4a81a8f880c2a4f15` и не отстаёт от него. KEX-40 PR #69 merge commit `1b5d14b041462db843890a5ad6b16ca3905e8661` находится в ancestry.
- CI #297 прошёл на кодовом HEAD `00da2189b1724efd2f440c3540c5cf8c8bf7d30a`: https://github.com/kex1tu/music_service/actions/runs/48894295540. Успешны все три Go Race shards, Playwright, static checks, Go tests, API types, Sandbox/SafeFS, production build, Docker image/application smoke и fail-closed aggregate `Verify & build`.
- Последующий полный CI #298 прошёл на PR HEAD `3cece678c32534994718c63953f0f7944e66f69f` после обновления операционной документации: https://github.com/kex1tu/music_service/actions/runs/48896000807. Повторно успешны Docker image build, runtime smoke и все aggregate inputs.
- Docker smoke в CI #297: image build 102s; Compose application runtime smoke 43s. В CI #298: image build 268s; runtime smoke 38s; image size 283.6 MiB. Проверены bootstrap/login/register/RBAC, React assets/deep links, SafeFS/FileManager, SQLite и media/staging persistence после restart/recreate, FFmpeg/ffprobe, yt-dlp local file transfer и cleanup temp, SIGTERM.
- CI #299 прошёл на PR HEAD `95244bb98a75bc0957241e374631046a73c1ab51` после добавления Docker-only fallback для bootstrap без Go на хосте: https://github.com/kex1tu/music_service/actions/runs/48897328051. Image build занял 95s, Compose runtime smoke — 37s; все Go Race shards, Playwright, static checks и `Verify & build` прошли.
- Dockerfile frontend и Node/Go/Debian base images закреплены по SHA-256 manifest digests. Bootstrap hash helper в CI fallback монтирует только необходимые read-only исходники, не весь репозиторий.
- Read-only review: GitHub review threads отсутствуют; отдельного внешнего review пока нет. Исправлены документационные расхождения по Docker install/network exposure и topology `nl_music`/`server2`.
- Ограничения: CI не обращается к внешним медиапровайдерам и не использует реальные cookies; provider-specific authentication/download и остановка in-flight provider job не проверены в Compose runtime. Child-process cancellation/reap на уровне `mediaexec.CommandContext` покрыт helper-process Go unit test. Независимое сравнение двух builds на byte-identical output не проводилось.
- PR #70 остаётся открытым Draft. Merge, GHCR publication и production deployment не выполнялись; для них требуется отдельное разрешение.
- Отдельный Dockerfile для тестов не входит в обязательный объём; он не добавляется без измеримого выигрыша.
