# Общая архитектура

Music Service — self-hosted приложение для поиска и загрузки музыки, ведения файловой медиатеки, редактирования метаданных, аудита и отслеживания релизов. Backend на Go и собранный React frontend поставляются одним бинарником. Это модульный монолит: функциональные модули имеют общие процесс, SQLite и файловую систему. Отдельных сервисов frontend, очереди или СУБД для работы приложения не требуется.

## Контекст и компоненты

```mermaid
flowchart TD
    B["Браузер пользователя"] -->|"HTTPS"| N["Reverse proxy при внешнем доступе"]
    N -->|"HTTP"| R
    B -.->|"Локальный HTTP"| R
    subgraph APP["Один Go-процесс music-manager"]
      R["Chi: HTTP routing и middleware"]
      R --> W["Embedded React / Vite assets"]
      R --> A["Accounts / auth"]
      R --> D["Downloader"]
      R --> L["FileManager / TagEditor"]
      R --> Q["Audit / Radar / Lyrics"]
      D --> S["Общие сервисы"]
      L --> S
      Q --> S
      S --> C["Scanner / Organizer / Resolver"]
      A --> DB["DAL / database/sql"]
      D --> DB
      L --> DB
      Q --> DB
      C --> DB
    end
    DB --> SQ[("SQLite WAL")]
    C --> FS["MUSIC_DIR / staging"]
    D --> P["yt-dlp / ffmpeg / ffprobe"]
    P --> FS
    S --> X["Внешние каталоги и источники"]
```

Диаграмма логическая: внешние процессы обработки медиа запускаются по необходимости; не каждый модуль обращается ко всем общим сервисам. Reverse proxy — инфраструктура развёртывания, а не часть Go-процесса.

## Ответственность слоёв

| Слой | Реализация |
| --- | --- |
| Composition root | [cmd/server/main.go](../../cmd/server/main.go) |
| HTTP | [internal/api/router.go](../../internal/api/router.go), обработчики и функциональные модули |
| Бизнес-логика | [internal/features](../../internal/features/) |
| Повторно используемые сервисы | [internal/services](../../internal/services/) |
| Безопасность, auth, HTTP и нормализация | [internal/core](../../internal/core/) |
| DAL и управление схемой | [internal/db](../../internal/db/), repository в модулях |
| Метаданные MP3 | [internal/id3](../../internal/id3/) |
| UI и встроенные ресурсы | [frontend/src](../../frontend/src/), [production embed](../../web/app_assets_production.go) |

## Основные потоки

- Загрузка: HTTP-команда → очередь и resolver → аудиоисточник → staging → обработка и теги → проверка пользователем → импорт → индекс.
- Медиатека: физические файлы и ID3 → Scanner → SQLite → HTTP-выборки; изменение файла согласуется с индексом.
- Радар: внешние каталоги → сопоставление с индексом → сохранённые релизы → действие пользователя через общую очередь.
- Аудит: индекс и текущие файлы → диагностика → явное действие администратора при исправлении.
- Аккаунт: регистрация или вход → подписанная cookie → проверка сессии и роли в Go → ограничение по владельцу.

Файлы и ID3 являются источником истины для физического содержимого медиатеки. SQLite хранит также самостоятельное состояние (аккаунты, очередь, радар и история проверок), которое нельзя целиком восстановить сканированием.

Подробнее: [backend](backend.md), [frontend](frontend.md), [хранение](storage.md), [развёртывание](deployment.md).
