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
| Интерфейс | `web/templates`, `web/static`, `web/embed.go` |

Источники: [сборка приложения](../../cmd/server/main.go), [роутер](../../internal/api/router.go).
