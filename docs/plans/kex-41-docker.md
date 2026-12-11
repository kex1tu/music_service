# KEX-41 — Docker, Compose и CI-контейнеризация

Статус: active. Linear: https://linear.app/kex1tu/issue/KEX-41. Размер: L (рекомендован; нативное числовое Estimate не меняется без подтверждённого mapping). Ветка: chore/KEX-41-docker-containerization.

## Цель и границы

Добавить воспроизводимый, дополнительный Docker способ поставки Music Service, сохранив неизменной архитектуру приложения: один Go binary с embedded React assets. Не создавать отдельные frontend/API/Nginx/SQLite сервисы.

Не менять business logic, API/OpenAPI, SQLite migrations, auth/RBAC, существующий systemd/manual deployment или production. Не публиковать image в GHCR и не выполнять merge/deploy без отдельного разрешения.

KEX-38 завершена. KEX-40 выполняется отдельно; его незавершённые коммиты не переносятся в KEX-41.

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

## Изоляция KEX-40

KEX-41 не меняет config/auth/session/users/roles/migrations/API/downloader ownership/RBAC и не использует ветку KEX-40. Не закреплять старые ADMIN_LOGIN / ADMIN_PASSWORD_HASH, не выдумывать bootstrap-команду и не создавать фиктивные учётные записи.

До merge KEX-40 допускаются Docker build, Compose config, runtime tools, non-root/read-only, bind mount persistence, image secret scan и проверка healthcheck contract. Полный запуск приложения, UI/API/auth smoke остаётся pending. После интеграции KEX-40: обновить env/bootstrap docs по фактическому контракту, синхронизировать ветку от develop, выполнить app health/UI/deep-link/API/auth smoke и полную повторную приёмку.

## CI и fail-closed gate

Отдельный Docker job выполняется из чистого checkout точного commit SHA. Он создаёт изолированные sentinel-файлы в секретных и пользовательских путях; Dockerfile обязан доказать, что .dockerignore исключил их из build context. После сборки smoke проверяет runtime dependencies, non-root/read-only, persistent mounts/recreate, healthcheck metadata и отсутствие sentinel во всех image layers.

Docker report добавлен в scripts/ci_gate.py и обязателен для агрегирующего Verify & build. Требуемые отчёты и jobs fail closed: failed/cancelled/skipped/missing report не могут дать зелёный gate. Имя существующего required check не меняется. Branch protection не меняется.

## Риски и откат

- SQLite consistency: backup только при остановленном сервисе; подготовить offline snapshot существующим --prepare-sqlite-snapshot, архивировать весь /data вместе с библиотекой и staging.
- Bind mount permissions: UID/GID должны соответствовать владельцу host каталогов; не использовать широкие права.
- KEX-40 contract: auth smoke не заявлять до интеграции; не обходить устаревшими env.
- Image update: сохранить предыдущий image tag и backup до обновления; при несовместимости вернуть предыдущий tag и восстановить согласованный backup.
- Systemd: не удалять и не изменять существующие unit, deploy script и workflow.

## Критерии приёмки

- Multi-stage production image собирает React и Go из исходников текущего commit, проверяет embedded assets и не использует локальный dist.
- Runtime содержит только Go binary, embedded React и необходимые runtime dependencies.
- Compose содержит ровно один сервис, три persistent mounts, non-root, read-only rootfs, init, restart policy, healthcheck и безопасный stop grace period.
- Build context и image layers автоматически проверяются на секреты и пользовательские данные.
- Docker build/container infrastructure smoke является обязательной частью Verify & build.
- Документация описывает install/update/backup/restore/troubleshooting и сохранение systemd.
- После merge KEX-40 выполнен полный application/auth smoke по актуальному контракту.
- Независимое read-only ревью не оставляет открытых P1/P2.
- Отдельный PR подготовлен; merge и production deploy требуют отдельного разрешения.
