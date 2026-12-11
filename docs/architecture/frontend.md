# Веб-интерфейс

После KEX-38 единственный production frontend — React + TypeScript + Vite. Исходники и lockfile находятся в `frontend/`; production build находится в `web/dist/` и встраивается в Go-бинарник через `web/app_assets_production.go`. Node.js нужен для разработки, проверок и сборки, но не для запуска сервиса (SYS-03). Обычная Go-сборка без тега `production` сохраняет API, но не обслуживает веб-страницу.

## Маршрутизация

- `GET /` и пользовательские deep links получают React shell. `/app/*` остаётся совместимым alias для старых ссылок; `/assets/*` раздаёт только существующие Vite assets.
- `/legacy/`, `/legacy/*` и `/static/*` возвращают 404. Параметр `FRONTEND_PRIMARY` удалён.
- `/?tagEditorJob=<id|all>` открывает React handoff; `/?code=...` остаётся совместимым MusicBrainz OAuth callback. Новый callback использует `/api/auth/musicbrainz/callback`.
- `GET /downloads` выбирает React document при `Accept: text/html` и JSON API при `Accept: application/json`. API, `/files/*`, `/tags/*`, `/lyrics/*` и маршруты аутентификации не перехватываются SPA fallback.
- `/api/stream` остаётся общим защищённым аудиотранспортом для предпрослушивания повторной загрузки. Маршруты глобального плеера и глобального поиска удалены; поиск внутри папки и AUD сохраняется.

Vite assets собираются и проверяются до `go build -tags production`. HTML отдаётся с `Cache-Control: no-cache`, хешированные assets — с долгим immutable cache. Откат релиза выполняется предыдущим проверенным бинарником через `scripts/deploy.sh`; переключения на Legacy frontend больше нет.

Архитектура компонентов и состояния описана в [целевой архитектуре](../plans/frontend-redesign/target-architecture.md) и [структуре frontend](../plans/frontend-redesign/frontend-structure.md).
