# Архитектура развёртывания

Production представляет собой один Go-бинарник с embedded React, локальной SQLite и файловой медиатекой. Node.js и pnpm входят в build environment, но не в runtime. Для обработки аудио используются внешние исполняемые файлы yt-dlp, ffmpeg и ffprobe.

## Артефакт

```mermaid
flowchart LR
  A[React / TypeScript] --> B[Vite build]
  B --> C[web/dist / music-assets]
  D[Go packages] --> E[go build -tags production]
  C --> E
  E --> F[bin/music-manager]
  F --> G[Production smoke]
  G --> H[Verified binary]
```

[scripts/build-production.sh](../../scripts/build-production.sh) устанавливает зависимости по lockfile, выполняет typecheck/lint/Vitest, собирает frontend, проверяет production routes и assets, компилирует CGO_ENABLED=0 Go binary и запускает smoke на временном окружении. [web/app_assets_production.go](../../web/app_assets_production.go) встраивает dist и валидирует ресурсы при открытии.

## Штатный runtime

```mermaid
flowchart TD
  U[Browser] --> N[Reverse proxy / TLS]
  N --> G[systemd music-manager.service]
  G --> B[Go binary and embedded SPA]
  B --> DB[(SQLite on local filesystem)]
  B --> M[MUSIC_DIR]
  B --> T[Staging]
  B --> P[External media tools]
  B --> X[External catalogs]
```

Согласно [music-manager.service](../../music-manager.service), процесс запускается от music:music, рабочий каталог /opt/music-manager, EnvironmentFile=/opt/music-manager/.env, ExecStart=/opt/music-manager/bin/music-manager. Включены Restart=on-failure, NoNewPrivileges, ProtectSystem=full, ProtectHome=read-only, PrivateTmp и другие ограничения; разрешённые write paths заданы unit. Пути конфигурации и действительные серверные настройки проверяются отдельно при выпуске.

Reverse proxy должен передавать /music-assets/* Go с неизменённым URI; приложение не использует /assets/ и не должно перехватывать ресурсы других сервисов. TLS и фактические домены зависят от окружения.

## Выпуск

Основной deployment — systemd. [Manual Deploy](../../.github/workflows/deploy.yml) запускается вручную из main для nl_music после проверок и сборки артефакта; проверяется SHA256. Скрипт [deploy.sh](../../scripts/deploy.sh) поддерживает отдельный выпуск на server2 (canary) и основной nl_music. Canary и продвижение выпуска — отдельные разрешённые операции; CI сам по себе не развёртывает production.

При обновлении сохраняются существующая SQLite и музыкальные файлы. db.Open выполняет миграции. Bootstrap администратора — отдельная команда для новой пустой таблицы пользователей. --reset-database не применяется при обычном выпуске: полный сброс уничтожает SQL-состояние. Резервирование и проверка совместимости БД нужны до выпуска; при сбое используется проверенный предыдущий артефакт и соответствующий backup, а не предположение, что старая программа понимает новую схему.

## Docker Compose

[Dockerfile](../../Dockerfile) и [compose.yaml](../../compose.yaml) предоставляют дополнительный single-container запуск. Сборка включает React и Go, runtime — тот же сервис, локальные данные монтируются отдельно. Compose не заменяет systemd workflow, не требует отдельной SQLite-системы или frontend-сервера и не является текущим способом production deployment.

Эта схема описывает конфигурацию репозитория, а не результат проверки доступности конкретных production-серверов.
