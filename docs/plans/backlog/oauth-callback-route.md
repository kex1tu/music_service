# Однозначная регистрация OAuth callback MusicBrainz

- **Цель и затронутые ID:** `SEC-03`, `API-01`, `SYS-05`.
- **Существенные границы:**
  - Входит: удаление дублирующей регистрации `GET /api/auth/musicbrainz/callback` внутри защищённой группы `authMiddleware` в `TagEditorModule.RegisterRoutes`, проверка поведения публичного callback и маршрута `GET /?code=...`.
  - Исключено: изменение защищённых маршрутов `/api/auth/musicbrainz/{login,status,disconnect}` и самого OAuth-протокола.
- **Области изменений:** `internal/api/router.go`, `internal/features/tageditor/feature.go`, `internal/api/router_test.go`, `internal/api/contract_group1_test.go`, `docs/api/divergences.md`.
- **Воспроизведение и результаты (на базе `2220e82`):**
  - Фактически: `GET /api/auth/musicbrainz/callback` зарегистрирован дважды — публично в `router.go` и под `authMiddleware` в `tageditor.Module.RegisterRoutes`; публичная доступность держится только на порядке регистрации в Chi.
  - Ожидается: единственный публичный маршрут `GET /api/auth/musicbrainz/callback` (со state-проверкой без обязательной `SameSite=Strict` сессионной cookie по `SEC-03`), без дублирующей регистрации под `authMiddleware`.
- **Критерии приёмки:**
  1. При отсутствии cookie сессии `GET /api/auth/musicbrainz/callback` продолжает отрабатывать через state-проверку (`403`/`400`/`200`), а `/login`, `/status`, `/disconnect` требуют авторизацию (`401`).
  2. В `chi.Walk` отсутствует повторная регистрация callback внутри защищённой группы, `TestOpenAPIRoutes` и `TestContract_Group1_AuthAndMusicBrainzOAuth` проходят.
  3. Пройдены `go test -v ./...` и сборка.
