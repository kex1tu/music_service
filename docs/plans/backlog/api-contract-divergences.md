# Расхождения HTTP API с принятыми требованиями (коммит `2220e82`)

Зафиксировано по итогам полной сверки OpenAPI (`API-01`) без изменения поведения приложения или требований.

| № | Требования | Ожидаемое поведение | Наблюдаемое поведение (`2220e82`) |
|---|---|---|---|
| 1 | `SEC-01`, `API-01` | Попытка traversal (`../../`) на стриминге возвращает `403` | `filemanager.Service.ResolvePath` оборачивает `sandbox.ErrPathTraversal` через `%v` (`ErrFileNotFound`), а `ResolveTrack` отдаёт `ErrTrackNotFound`; `GET /files/stream`, `/api/stream`, `/api/tracks/{id}/stream`, `/api/library/stream/{id}/chunks*` возвращают `404 text/plain` |
| 2 | `SEC-01`, `API-01` | Несуществующий путь внутри `MUSIC_DIR` возвращает `404`, выход из песочницы — `403` | `FixTagIssue`, `BackfillAlbumCover`, `CatalogMatchAlbumDetails` (`audit/service.go`) возвращают `404` при ошибке `PathSandbox.Resolve` без traversal и `500` при `os.ErrNotExist` |
| 3 | `API-01` | JSON-тела ошибок передаются с `Content-Type: application/json` (`ErrorResponse`) | `auth.Middleware` (`401`), `AuthHandler.Login` (`400`/`401`), `LyricsHandler` (`400`/`500`, кроме `SaveLyrics` `500`) и `StreamAudio`/`StreamTrack` (`400`/`404`) вызывают `http.Error` (`text/plain; charset=utf-8` с JSON-строкой) |
| 4 | `DL-01`, `API-01` | Явное решение по загрузке `.torrent` в спецификации и обработчике | `POST /downloads/torrent` валидирует multipart-форму и `.torrent`, затем всегда возвращает `400 {"status":"error","message":"..."}` (отличный от `ErrorResponse` формат) |
| 5 | `DL-08`, `API-01` | Повтор несуществующей задачи `POST /downloads/{id}/retry` возвращает `404` | `downloader.Service.RetryJob` возвращает `fmt.Errorf` без `ErrJobNotFound`, из-за чего `respondQueueChangeError` отвечает `400` |
| 6 | `SEC-03`, `API-01` | Однозначная регистрация публичного OAuth callback без дубля в защищённой группе | `GET /api/auth/musicbrainz/callback` зарегистрирован и на верхнем уровне `router.go` (публично), и внутри `TagEditorModule` (`authMiddleware`), а `GET /?code=...` также делегирует в callback |
| 7 | `RADAR-01`, `API-01` | Несуществующий артист в `POST /api/radar/artists/{name}/custom-links` даёт `404` | При отсутствии `artist_id` в JSON `resolveTrackedArtistID` возвращает нетипизированную ошибку (`500`), а `404` возвращается только при переданном несуществующем `artist_id` |

Дополнительное наблюдение из сверки схем: для изменений поведения приложения или уточнения требований по пунктам 1–7 требуется отдельная задача.
