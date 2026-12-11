# Архитектура Music Manager

`cmd/server/main.go` собирает конфигурацию, SQLite, файловые песочницы, общие сервисы и функциональные модули. `internal/api/router.go` связывает обработчики Chi с этими модулями и встроенным веб-интерфейсом.

| Область | Основная реализация |
| --- | --- |
| Загрузки | `internal/features/downloader`, общие сервисы resolver, downloader и downloadmedia |
| Медиатека и теги | `internal/features/filemanager`, `internal/features/tageditor`, organizer, scanner и ID3 |
| Аудит и радар | `internal/features/audit`, `internal/features/radar` |
| Тексты | `internal/api/handlers`, сервис lyrics |
| Файлы и сессии | `internal/core` |
| Аккаунты и роли | `internal/features/accounts`, `internal/core/auth`, SQLite migration 017 |
| Индекс, очередь и настройки | `internal/db` |
| Интерфейс | `frontend/src`, `web/dist`, `web/app_assets_production.go` |

Первый администратор создаётся одноразовой командой `music-manager bootstrap-admin --email <email>` до запуска сервера. Публичная регистрация создаёт только роль `user`; роли и владение заданиями проверяются backend по данным SQLite.

Production React frontend обслуживается на `GET /`; прежний React mount `/app/*` — compatibility alias. `/legacy/*` и `/static/*` удалены. `GET /downloads` разделяет HTML navigation и JSON API по `Accept`; backend contracts не меняются.

Источники: [сборка приложения](../../cmd/server/main.go), [роутер](../../internal/api/router.go), [архитектура frontend](frontend.md).
