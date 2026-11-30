# Исправление кодов статусов и предложение по унификации ошибок API

- **Цель и затронутые ID:** `SEC-01`, `AUD-02`, `DL-08`, `RADAR-01`, `API-01`, `SYS-05`.
- **Существенные границы:**
  - Входит: возврат `403` при traversal на стриминге и в аудите (`FixTagIssue`, `BackfillAlbumCover`, `CatalogMatchAlbumDetails`), `404` при отсутствии файла/каталога в `MUSIC_DIR`, `404` в `RetryJob` при неизвестном `jobID` и в `POST /api/radar/artists/{name}/custom-links` при неизвестном имени артиста.
  - Согласовано владельцем (унификация JSON-ошибок): перевод `auth.Middleware`, `AuthHandler.Login`, `LyricsHandler` и `StreamAudio`/`StreamTrack` с `http.Error` (`text/plain`) на `httputil.RespondError` (`application/json`, `ErrorResponse`).
  - Исключено: изменение логики `POST /downloads/torrent` и маршрутов OAuth callback (отдельные задачи).
- **Области изменений:** `internal/features/filemanager/`, `internal/features/audit/`, `internal/features/downloader/`, `internal/features/radar/`, `internal/db/`, `internal/core/auth/`, `internal/api/handlers/`, `docs/api/openapi/`.
- **Воспроизведение и результаты (на базе `2220e82`):**
  - Фактически: traversal на `/files/stream` и `/api/tracks/{id}/stream` даёт `404`; `CatalogMatchAlbumDetails`/`BackfillAlbumCover` отдают `404` на `Resolve` и `500` на `os.ErrNotExist`; `RetryJob` без задачи отдаёт `400`; `custom-links` по неизвестному имени без `artist_id` отдаёт `500`; `http.Error` отдаёт `text/plain`.
  - Ожидается: `403` на обход песочницы (`SEC-01`), `404` на отсутствующий трек/папку/задачу/артиста (`API-01`, `DL-08`, `RADAR-01`); при утверждении предложения — `application/json` `ErrorResponse` для JSON-ошибок API.
- **Шаги реализации:**
  1. Сохранить `sandbox.ErrPathTraversal` в `filemanager.Service.ResolvePath`/`ResolveTrack` и `audit.Service` (`FixTagIssue`, `BackfillAlbumCover`, `CatalogMatchAlbumDetails`), отличать `os.ErrNotExist` как `404`.
  2. Возвращать `ErrJobNotFound` из `downloader.Service.RetryJob` при `!ok` и `sql.ErrNoRows` при отсутствии артиста в `db.UpdateArtistCustomLinks`.
  3. Унифицировать формат ошибок (`httputil.RespondError`, `application/json`, `ErrorResponse`) в `auth.Middleware`, `AuthHandler.Login`, `LyricsHandler` и `StreamAudio`/`StreamTrack`, затем обновить `docs/api/openapi/`, `internal/api/contract_*_test.go` и `docs/api/divergences.md`.
- **Критерии приёмки:**
  1. HTTP-тесты через `NewRouter` подтверждают `403` для traversal, `404` для отсутствующих файлов, задач и артистов (по имени и ID).
  2. Повторно воспроизведены исходные сценарии всех 5 дефектов и проверены `TestOpenAPIRoutes` и `TestContract_*`.
  3. Пройдены `go test -v ./...`, `go test -race` по затронутым пакетам и сборка.
