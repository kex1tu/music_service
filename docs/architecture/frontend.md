# Веб-интерфейс

После KEX-38 единственный production frontend — React + TypeScript + Vite. Исходники и lockfile находятся в `frontend/`; production build находится в `web/dist/` и встраивается в Go-бинарник через `web/app_assets_production.go`. Node.js нужен для разработки, проверок и сборки, но не для запуска сервиса (SYS-03). Обычная Go-сборка без тега `production` сохраняет API, но не обслуживает веб-страницу.

## Маршрутизация

- `GET /` и пользовательские deep links получают React shell. `/app/*` остаётся совместимым alias для старых ссылок; `/music-assets/*` раздаёт только существующие Vite assets; прежний `/assets/` зарезервирован для других сервисов reverse proxy и в Go возвращает 404.
- `/legacy/`, `/legacy/*` и `/static/*` возвращают 404. Параметр `FRONTEND_PRIMARY` удалён.
- `/?tagEditorJob=<id|all>` открывает React handoff. Поиск метаданных MusicBrainz использует публичный API без OAuth callback.
- `GET /downloads` выбирает React document при `Accept: text/html` и JSON API при `Accept: application/json`. API, `/files/*`, `/tags/*`, `/lyrics/*` и маршруты аутентификации не перехватываются SPA fallback.
- `/api/stream` остаётся общим защищённым аудиотранспортом для предпрослушивания повторной загрузки. Маршруты глобального плеера и глобального поиска удалены; поиск внутри папки и AUD сохраняется.

Vite assets собираются и проверяются до `go build -tags production`. HTML отдаётся с `Cache-Control: no-cache`, хешированные assets — с долгим immutable cache. Откат релиза выполняется предыдущим проверенным бинарником через `scripts/deploy.sh`; переключения на Legacy frontend больше нет.

Архитектура компонентов и состояния описана в [целевой архитектуре](../plans/frontend-redesign/target-architecture.md) и [структуре frontend](../plans/frontend-redesign/frontend-structure.md).

## Аккаунт и роли в React

Маршрут `/account` использует общий TanStack Query session state из `/api/auth/me`. Вход и регистрация работают через типизированный API-клиент; успешный ответ обновляет auth cache, выход очищает сессию и пользовательские query caches. UI отображает email и роль из backend response.

Компоненты, изменяющие опубликованную медиатеку или глобальное состояние, получают роль из серверной сессии и скрывают write actions для `user`. Library page сохраняет просмотр общей медиатеки, но не показывает редактор опубликованных тегов, удаление папок и multi-release editor. Backfill, audit write actions, Radar scans/custom links, redownload и глобальные queue controls доступны только admin. Staging editor и job-specific queue actions остаются доступны владельцу задания. Эти UI-ограничения дополняют, но не заменяют RBAC в Go.
