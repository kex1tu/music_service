# Архитектура Music Manager

`cmd/server/main.go` собирает конфигурацию, SQLite, файловые песочницы, общие сервисы и функциональные модули. `internal/api/router.go` связывает обработчики Chi с этими модулями и встроенным веб-интерфейсом.

| Область | Основная реализация |
| --- | --- |
| Загрузки | `internal/features/downloader`, общие сервисы resolver, downloader и downloadmedia |
| Медиатека и теги | `internal/features/filemanager`, `internal/features/tageditor`, organizer, scanner и ID3 |
| Аудит и радар | `internal/features/audit`, `internal/features/radar` |
| Тексты | `internal/api/handlers`, сервис lyrics |
| Файлы и сессии | `internal/core` |
| Индекс, очередь и настройки | `internal/db` |
| Интерфейс | `frontend/src`, `web/dist`, `web/templates`, `web/static`, `web/embed.go` |

Production React frontend обслуживается на `GET /`, Legacy остаётся доступен на `/legacy/`, прежний React mount `/app/*` — compatibility alias. `GET /downloads` разделяет HTML navigation и JSON API по `Accept`; backend contracts не меняются.

Источники: [сборка приложения](../../cmd/server/main.go), [роутер](../../internal/api/router.go), [архитектура frontend](frontend.md).
