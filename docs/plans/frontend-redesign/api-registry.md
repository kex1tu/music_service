# Реестр API фронтенда

Реестр проверенных вызовов текущего фронтенда и отдельно отмеченных неподтверждённых операций. Источники: `web/static/js/api/client.js`, `web/static/js/**/*.js`, `web/templates/**/*.html`, `../../api/openapi/openapi.yaml`, `../../../internal/api/router.go`, `../../api/divergences.md`.

Статус OpenAPI: `+` описан в спецификации, `-` не описан. Единица подсчёта — HTTP method + нормализованный маршрут (без query string); `GET/HEAD` — две операции, одинаковый маршрут с разными телами запроса считается один раз. В OpenAPI на текущем дереве 214 путей и 229 операций; в таблицах A–H — 114 уникальных операций, из них 111 с подтверждённым использованием legacy UI и 3 зарегистрированных, но неподтверждённых (`C13`, `C15`, `D14`). Зарегистрированные Chi-маршруты — отдельная категория: их полный подсчёт требует обхода фактически собранного роутера со всеми модулями и здесь не подменяется числом OpenAPI. Подтверждённые алиасы перечислены ниже и не прибавляются к используемым UI операциям.

## A. Аутентификация

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| A1 | POST | `/login` | `login_modal.js` `doLogin()` | `application/json` | 200, 400/401 | `http.Error` `text/plain` | `+` | `../../api/divergences.md#3` — 401 `text/plain` |
| A2 | POST | `/logout` | `app_store.js` `logout()` | `application/json` | 200 | `application/json` | `+` | — |
| A3 | GET | `/api/auth/me` | `app_store.js` `checkAuth()` | `application/json` | 200 (`authenticated:true/false`) | `application/json` | `+` | Не использует auth middleware; защищённые маршруты дают 401 `text/plain` |
| A4 | GET | `/api/auth/musicbrainz/status` | `sources.js` | `application/json` | 200 | `text/plain` | `+` | — |
| A5 | POST | `/api/auth/musicbrainz/disconnect` | `sources.js` | `application/json` | 200 | `text/plain` | `+` | — |

## B. Загрузки (Downloader)

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| B1 | POST | `/downloads` | `downloader.js` `submitDownload()`, `preflight.js` `startDownload()`, `radar.js` `downloadRelease()` | `application/json` | 200 | `application/json` | `+` | — |
| B2 | POST | `/downloads/batch` | `batch.js` `submitBatchDownloads()` | `application/json` | 200 | `application/json` | `+` | — |
| B3 | DELETE | `/downloads/{id}` | `downloader.js` `cancelJob()`, `queue_manager.js` `cancelJob()` | — | 200 | `application/json` | `+` | — |
| B4 | GET | `/downloads/{id}` | `polling.js` `poll()`, `queue_manager.js` | — | 200, 404 | `application/json` | `+` | — |
| B5 | POST | `/downloads/{id}/retry` | `downloader.js` `retryJob()`, `queue_manager.js` `retryJob()` | — | 200, 400 | `application/json` | `+` | `../../api/divergences.md#5` — 400 вместо 404 |
| B6 | GET | `/downloads/{id}/tracks` | `polling.js` `openTagEditorForJob()`, `queue_editor_bridge.js` | — | 200 | `application/json` | `+` | — |
| B7 | POST | `/downloads/preflight` | `downloader.js` preflight, `preflight.js` `fetchPreflight()` | `application/json` | 200 | `application/json` | `+` | — |
| B8 | POST | `/downloads/clear-completed` | `queue_manager.js` `clearCompleted()` | — | 200 | `application/json` | `+` | alias `DELETE /downloads/completed` тоже существует |
| B9 | POST | `/downloads/pause` | `queue_manager.js` `pauseQueue()` | — | 200 | `application/json` | `+` | — |
| B10 | POST | `/downloads/resume` | `queue_manager.js` `resumeQueue()` | — | 200 | `application/json` | `+` | — |
| B11 | POST | `/downloads/retry-failed` | `queue_manager.js` `retryAllFailed()` | — | 200 | `application/json` | `+` | — |
| B12 | GET | `/downloads/queue/summary` | `queue_manager.js` `fetchQueue()` | — | 200 | `application/json` | `+` | — |
| B13 | GET | `/api/downloads/candidates` | `source_picker.js` `searchCandidates()` | — | 200 | `application/json` | `+` | — |
| B14 | GET | `/api/downloads/soundcloud/search` | `soundcloud_search.js` | — | 200 | `application/json` | `+` | — |
| B15 | GET | `/downloads/discography` | `discography.js` | — | 200 | `application/json` | `+` | — |
| B16 | POST | `/downloads/torrent` | `torrent.js` `uploadTorrentFile()` | `multipart/form-data` | 400 | `{"status":"error"}` не `ErrorResponse` | `+` | `../../api/divergences.md#4` — стаб, планируется 501 |
| B17 | GET | `/api/downloads/preview` | `source_picker.js` `togglePreview()` | — | 200 `audio/mpeg` | — | `+` | — |
| B18 | POST | `/api/downloads/tracks/{trackId}/switch-version` | `versions.js` `switchTrackVersion()` | `application/json` | 200 | `application/json` | `+` | — |
| B19 | POST | `/api/downloads/tracks/{trackId}/bind-source` | `source_picker.js` | `application/json` | 200 | `application/json` | `+` | — |
| B20 | POST | `/api/downloads/backfill/bind-source` | `source_picker.js` `bindDirectUrl()` | `application/json` | 200 | `application/json` | `+` | — |
| B21 | POST | `/api/downloads/release-candidates/parse-url` | `release_source_picker.js`, `soundcloud_search.js` | `application/json` | 200 | `application/json` | `+` | — |
| B22 | GET | `/api/downloads/release-candidates` | `release_source_picker.js` | — | 200 | `application/json` | `+` | — |
| B23 | POST | `/api/downloads/releases/switch-source` | `release_source_picker.js` | `application/json` | 200 | `application/json` | `+` | — |
| B24 | GET | `/downloads` | `queue_manager.js` `fetchQueue()` через `api.downloader.list()` | — | 200 | `application/json` | `+` | — |

## C. Теги и каталог (TagEditor / Catalog)

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| C1 | GET | `/tags?path=` | `workstation_navigation.js` | — | 200 | `application/json` | `+` | — |
| C2 | POST | `/tags` | `tag_editor/saver.js` | `application/json` | 200 | `application/json` | `+` | — |
| C3 | POST | `/tags/batch` | `workstation_save.js`, `polling.js` `acceptJobDirectly()` | `application/json` | 200 | `application/json` | `+` | PUT alias тоже существует |
| C4 | POST | `/tags/recognize-audio` | `tag_editor/recognition.js` | `application/json` | 200 | `application/json` | `+` | — |
| C5 | GET | `/tags/cover?path=` | `workstation_navigation.js`, `polling.js`, `loader.js` | — | 200 `image/*` | — | `+` | — |
| C6 | GET | `/tags/covers/search?query=` | `workstation_covers.js`, `tag_editor/covers.js` | — | 200 `application/json` | — | `+` | — |
| C7 | POST | `/files/rename-pattern` | `workstation_actions.js` `applyPatternDiff()` — переименование файлов; преобразования тегов выполняются локально и сохраняются через C3 | `application/json` | 200 | `application/json` | `+` | — |
| C8 | GET | `/tags/deezer/albums?query=` | `tag_editor/deezer.js` | — | 200 `application/json` | — | `+` | — |
| C9 | GET | `/tags/deezer/albums/{id}` | `tag_editor/deezer.js` | — | 200 `application/json` | — | `+` | — |
| C10 | GET | `/tags/deezer/tracks?query=` | `tag_editor/deezer.js` | — | 200 `application/json` | — | `+` | — |
| C11 | GET | `/tags/deezer/tracks/{id}` | `tag_editor/deezer.js` | — | 200 `application/json` | — | `+` | — |
| C12 | GET | `/api/catalog/search` | `sources.js` | — | 200 `application/json` | — | `+` | — |
| C13 | GET | `/api/catalog/deezer/album/{id}` | — | — | 200 | — | `+` | unverified — не используется фронтендом напрямую |
| C14 | GET | `/api/catalog/musicbrainz/release/{id}` | `sources.js` | — | 200 | — | `+` | — |
| C15 | GET | `/api/catalog/shazam/track/{id}` | — | — | 200 | — | `+` | unverified |

## D. Файлы и стриминг (FileManager)

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| D1 | GET | `/files?path=` | `workstation_navigation.js` `loadDirectory()` | — | 200 | `application/json` `DirectoryListingResponse` | `+` | — |
| D2 | DELETE | `/files?path=` | `app_store.js` `executeDeleteConfirm()`, `tag_audit.js` `deleteCensoredTrack()` | — | 200 | `application/json` | `+` | — |
| D3 | DELETE | `/files` | `app_store.js` `executeDeleteConfirm()` batch | `application/json` | 200 | `application/json` | `+` | — |
| D4 | POST | `/files/rename` | `workstation_actions.js` | `application/json` | 200 | `application/json` | `+` | — |
| D5 | POST | `/files/reorganize` | `audit/fixes.js` | `application/json` | 200 | `application/json` | `+` | — |
| D6 | POST | `/files/redownload` | `app_store.js` `executeRedownloadConfirm()` | `application/json` | 200 | `application/json` | `+` | — |
| D7 | POST | `/files/redownload/{jobID}/confirm` | `app_store.js` `confirmRedownloadReplacement()` | `application/json` | 200 | `application/json` | `+` | — |
| D8 | GET | `/files/search?query=` | `header_search.js` `performSearch()` | — | 200 | `application/json` `SearchLibraryResult` | `+` | — |
| D9 | GET | `/files/stream` | `confirmations.html`, `downloader_queue.html`, `downloader_active.html` | — | 200/206 `audio/mpeg` | — | `+` | `../../api/divergences.md#1` — 404 вместо 403 sandbox |
| D10 | GET | `/api/stream` | шаблоны очереди | — | 200/206 `audio/mpeg` | — | `+` | `../../api/divergences.md#1` |
| D11 | GET | `/api/tracks/{id}/stream` | `player.js` `playTrack()` | — | 200/206 `audio/*` | — | `+` | `../../api/divergences.md#1` — nested folder 404 |
| D12 | GET | `/api/tracks/{id}/metadata` | `player.js` `fetchTrackSpecs()` | — | 200 | `application/json` | `+` | — |
| D13 | GET | `/api/tracks/{id}/cover` | `player_tab.html` | — | 200 `image/*` | — | `+` | — |
| D14 | GET | `/api/library/tracks` | `api/client.js` `libraryTracks()` | — | 200 | `application/json` | `+` | unverified — не используется фронтендом |

## E. Аудит (Audit)

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| E1 | GET | `/files/audit/summary` | `library_audit.js` `loadSummary()` | — | 200 | `application/json` | `+` | — |
| E2 | POST | `/files/audit/refresh` | `library_audit.js` `loadAll()` | — | 200 | `application/json` | `+` | — |
| E3 | GET | `/files/audit/search` | `library_audit.js` (через search) | — | 200 | `application/json` | `+` | — |
| E4 | GET | `/files/audit/invalid-paths` | `library_audit.js` `loadInvalidPaths()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` — 404/500 инверсия |
| E5 | POST | `/files/audit/fix-path` | `audit/fixes.js` `fixPath()` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E6 | POST | `/files/audit/fix-all-paths` | `audit/fixes.js` `fixAllPaths()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E7 | POST | `/files/audit/reorganize` | `audit/fixes.js` `reorganizeLibrary()` | — | 200 | `application/json` | `+` | — |
| E8 | POST | `/files/audit/normalize-navidrome` | `audit/fixes.js` `normalizeNavidrome()` | — | 200 | `application/json` | `+` | — |
| E9 | GET | `/files/audit/duplicates` | `library_audit.js` `loadDuplicates()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E10 | POST | `/files/audit/duplicates/fix` | `audit/fixes.js` `fixDuplicateGroup()` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E11 | POST | `/files/audit/duplicates/fix-all` | `audit/fixes.js` `fixAllDuplicates()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E12 | GET | `/files/audit/missing-lyrics` | `library_audit.js` `loadMissingLyrics()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E13 | POST | `/files/audit/missing-lyrics/fetch-all` | `audit/lyrics_batch.js` `startBatchLyricsFetch()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E14 | GET | `/files/audit/missing-lyrics/progress` | `audit/lyrics_batch.js` `checkLyricsProgress()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E15 | GET | `/files/audit/missing-covers` | `library_audit.js` `loadMissingCovers()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E16 | POST | `/files/audit/missing-covers/backfill` | `audit/covers_batch.js` `backfillSingleCover()` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E17 | POST | `/files/audit/missing-covers/backfill-all` | `audit/covers_batch.js` `backfillAllCovers()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E18 | GET | `/files/audit/missing-covers/progress` | `audit/covers_batch.js` `checkCoversProgress()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E19 | POST | `/files/audit/missing-covers/cancel` | `audit/covers_batch.js` `cancelCoversBackfill()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E20 | GET | `/files/audit/non-en-genres` | `library_audit.js` `loadNonEnGenres()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E21 | POST | `/files/audit/retag-genres` | `audit/fixes.js` `autoRetagGenres()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E22 | GET | `/files/audit/incomplete-albums` | `catalog_matcher.js` `loadIncompleteAlbums()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E23 | GET | `/files/audit/incomplete-albums/catalog-match` | `catalog_matcher.js` `matchCatalog()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E24 | GET | `/files/audit/incomplete-albums/editor-data` | `queue_editor_bridge.js`, `catalog_matcher.js` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E25 | POST | `/files/audit/incomplete-albums/download-missing` | `catalog_matcher.js` `downloadMissing()` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E26 | GET | `/files/audit/tag-issues` | `tag_audit.js` `loadTagIssues()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E27 | POST | `/files/audit/tag-issues/fix` | `tag_audit.js` `fixTagIssue()` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E28 | POST | `/files/audit/tag-issues/fix-safe` | `tag_audit.js` `fixSafeTagIssues()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E29 | POST | `/files/audit/tag-issues/fix-selected` | `tag_audit.js` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E30 | POST | `/files/audit/tag-issues/fix-all` | `tag_audit.js` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E31 | GET | `/files/audit/tag-issues/catalog-match` | `tag_audit.js` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E32 | GET | `/files/audit/tag-issues/catalog-match-album` | `tag_audit.js` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E33 | POST | `/files/audit/tag-issues/apply-catalog` | `tag_audit.js` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E34 | POST | `/files/audit/tag-issues/apply-catalog-album` | `tag_audit.js` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E35 | GET | `/files/audit/artist-conflicts` | `library_audit.js` `loadArtistConflicts()` | — | 200 | `application/json` | `+` | `../../api/divergences.md#2` |
| E36 | POST | `/files/audit/artist-conflicts/resolve` | `library_audit.js` `resolveArtistConflict()` | `application/json` | 200 | `application/json` | `+` | `../../api/divergences.md#2` |

## F. Цензура (Censorship)

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| F1 | GET | `/api/audit/censorship` | `censorship.js` `refresh()` | — | 200 | `application/json` | `+` | — |
| F2 | POST | `/api/audit/censorship` | `censorship.js` `start()` | — | 202 | `application/json` | `+` | — |
| F3 | GET | `/api/audit/censorship/{runID}/items` | `censorship.js` `refresh()` | — | 200 | `application/json` | `+` | — |
| F4 | POST | `/api/audit/censorship/{runID}/{action}` | `censorship.js` `action()` | — | 200 | `application/json` | `+` | — |
| F5 | POST | `/api/audit/censorship-items/{itemID}/decision` | `censorship.js` `decide()` | `application/json` | 200 | `application/json` | `+` | — |
| F6 | POST | `/api/audit/censorship-items/{itemID}/relink` | `censorship.js` `saveAudio()` | `application/json` | 200 | `application/json` | `+` | — |
| F7 | GET/HEAD | `/api/audit/censorship-items/{itemID}/audio` | `censorship.js` `listen()` | — | 200/206 `audio/mpeg` | — | `+` | — |

## G. Release Radar

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| G1 | GET | `/api/radar/feed` | `radar.js` `fetchFeed()` | — | 200 | `application/json` | `+` | — |
| G2 | GET | `/api/radar/unread-count` | `radar.js` `fetchUnreadCount()` | — | 200 | `application/json` | `+` | — |
| G3 | GET | `/api/radar/artists` | `radar.js` `fetchArtists()` | — | 200 | `application/json` | `+` | — |
| G4 | POST | `/api/radar/artists/{name}/custom-links` | `radar.js` `saveCustomLinks()` | `application/json` | 200, 500 | `application/json` | `+` | `../../api/divergences.md#7` — 500 вместо 404 |
| G5 | GET | `/api/radar/artists/{name}/discography` | `radar.js` `openDiscography()` | — | 200 | `application/json` | `+` | — |
| G6 | POST | `/api/radar/scan` | `radar.js` `triggerScan()` | `application/json` | 200 | `application/json` | `+` | — |
| G7 | GET | `/api/radar/progress` | `radar.js` `pollProgress()` | — | 200 | `application/json` | `+` | — |
| G8 | POST | `/api/radar/cancel` | `radar.js` `cancelScan()` | — | 200 | `application/json` | `+` | — |
| G9 | POST | `/api/radar/releases/{id}/status` | `radar.js` `setReleaseStatus()` | `application/json` | 200 | `application/json` | `+` | — |

## H. Тексты (Lyrics)

| # | Метод | Путь | Используется в | Content-Type | Статусы | Формат ошибки | OpenAPI | Отклонения |
|---|---|---|---|---|---|---|---|---|
| H1 | GET | `/lyrics?path=` | `lyrics_modal.js`, `player.js` | — | 200 | `application/json` | `+` | — |
| H2 | POST | `/lyrics` | `lyrics_modal.js` `saveLyrics()`, `tag_editor/lyrics.js` | `application/json` | 200, 400/500 | `http.Error` `text/plain` | `+` | `../../api/divergences.md#3` |
| H3 | DELETE | `/lyrics?path=` | `lyrics_modal.js` `deleteLyrics()` | — | 200 | `application/json` | `+` | — |
| H4 | GET | `/lyrics/search` | `lyrics_modal.js` `searchOnline()`, `tag_editor/lyrics.js` | — | 200, 400/500 | `http.Error` `text/plain` | `+` | `../../api/divergences.md#3`, `GET /lyrics/search` не покрыт router-тестами |

## Явные расхождения (развернуто в docs/api/divergences.md)

1. **Sandbox 404 вместо 403** — `GET /files/stream`, `/api/stream`, `/api/tracks/{id}/stream`, `/api/library/stream/{id}/chunks*` возвращают 404 при обходе песочницы вместо 403 (`SEC-01`, `D9`, `D10`, `D11`).
2. **404/500 инверсия в аудите** — методы аудита оборачивают ошибки `Resolve` в `ErrFolderNotFound`/`ErrFileNotFound` (404), а отсутствующий файл внутри `MUSIC_DIR` даёт нетипизированную 500 (`E4`–`E36`).
3. **text/plain вместо JSON ошибок** — `auth.Middleware` (401), `Login` (400/401), `LyricsHandler` (400/500), `StreamAudio`/`StreamTrack` (400/403/404) используют `http.Error` с `text/plain` вместо `application/json` `ErrorResponse` (`A1`, `A3`, `H2`, `H4`, `D9`–`D11`).
4. **Torrent стаб** — `POST /downloads/torrent` всегда возвращает 400 `{"status":"error",...}`, не `ErrorResponse`, без разделения отключённой функции и ошибки клиента (`B16`). Планируется 501.
5. **Retry 400 вместо 404** — `POST /downloads/{id}/retry` для несуществующей задачи возвращает 400 вместо 404 (`B5`).
6. **Дублирующая регистрация MusicBrainz callback** — закрыта (Issue #32).
7. **Radar custom-links 500 вместо 404** — неизвестный артист по имени даёт 500 вместо 404 (`G4`).

## Непокрытыеrouter-тестами операции OpenAPI (13)

28 alias-операции и 13 непокрытых: censorship, массовые исправления аудита, `POST /downloads/clear-completed`, `GET /lyrics/search`. Источник: `internal/api/contract_group3_test.go`, `internal/api/openapi_contract_test.go`.

## frontend-вызовы мимо `api/client.js`

Множество модулей вызывают `window.api.raw()` напрямую, минуя типизированные методы `api.downloader`, `api.tags`, `api.files`, `api.audit`, `api.radar`, `api.lyrics`, `api.auth`, `api.catalog`. Полный список путей через `raw()` — в разделе «Источники» выше (см. `grep raw(` по `web/static/js`).

## Неподтверждённое

- `C13`, `C15`, `D14` — эндпоинты существуют в OpenAPI, но подтверждённого использования фронтендом не найдено (unverified).
- Точные тела ответов и запроса для каждого эндпоинта требуют сверки с обработчиками `internal/api/handlers/`.

## Операции OpenAPI, НЕ используемые фронтендом

На текущем дереве OpenAPI содержит 229 операций, таблицы A–H — 114 уникальных method + route, 111 подтверждённых в legacy UI и 3 неподтверждённых. Подтверждённые алиасы ниже не используются UI. Остальные операции OpenAPI нельзя автоматически считать алиасами или используемыми без сверки вызовов и зарегистрированного роутера.

### Подтверждённые алиасы

| Группа | Пути ( OpenAPI ) | Причина неиспользования |
|---|---|---|
| Alias `/api/library/audit/*` | `GET/POST /api/library/audit/refresh`, `GET /api/library/audit/search`, `GET /api/library/audit/summary` | Фронтенд использует `/files/audit/*` |
| Alias `/duplicates/*` | `GET/POST /duplicates`, `POST /duplicates/fix|fix-all|resolve` | Фронтенд использует `/files/audit/duplicates*` |
| Alias `/api/duplicates/*` | `GET/POST /api/duplicates`, `POST /api/duplicates/fix|fix-all|resolve` | Фронтенд использует `/files/audit/duplicates*` |
| Alias `/api/files/*` | `GET/DELETE /api/files`, `POST /api/files/redownload/{jobID}/confirm`, `POST /api/files/rename`, `GET /api/files/search` | Фронтенд использует `/files*` (без префикса `/api`) |
| Alias `/tags/audit/*` | `POST /tags/audit/apply-catalog|apply-catalog-album`, `GET /tags/audit/catalog-match|catalog-match-album`, `POST /tags/audit/fix|fix-all|fix-safe|fix-selected` | Фронтенд использует `/files/audit/tag-issues*` |
| Alias `/tags/deezer-*` | `GET /tags/deezer-album-details`, `GET /tags/deezer-track-details`, `GET /tags/search-deezer-albums`, `GET /tags/search-deezer-tracks` | Фронтенд использует `/tags/deezer/albums*`, `/tags/deezer/tracks*` |
| Alias `/backfill/*` | `POST /backfill/covers|covers-all|download-missing`, `GET /backfill/editor-data` | Фронтенд использует `/files/audit/missing-covers*`, `/files/audit/incomplete-albums*` |
| Alias `/downloads/*` для выбора источника | `GET /downloads/candidates`, `/downloads/soundcloud/search`, `/downloads/preview`, `/downloads/release-candidates`; `POST /downloads/tracks/{trackId}/switch-version`, `/downloads/tracks/{trackId}/bind-source`, `/downloads/backfill/bind-source`, `/downloads/release-candidates/parse-url`, `/downloads/releases/switch-source` | Соответствующие сценарии UI вызывают `/api/downloads/*` |
| Alias `/files/audit/censorship*` | `GET/POST /files/audit/censorship*`, `POST /files/audit/censorship-items/{itemID}/decision`, `/relink`; `GET/HEAD /files/audit/censorship-items/{itemID}/audio` | `censorship.js` вызывает `/api/audit/censorship*` |
| Alias `/puddletag/*` | `POST /puddletag/batch`, `POST /puddletag/rename-pattern` | Фронтенд использует `/tags/batch` и `/files/rename-pattern` |
| Alias `/api/tags/*` | `GET/POST /api/tags`, `POST /api/tags/batch`, `GET /api/tags/cover`, `GET /api/tags/covers/search`, `GET /api/tags/deezer/*`, `POST /api/tags/recognize-audio`, `POST /api/tags/rename-pattern` | Фронтенд использует `/tags*`, кроме переименования файлов через `/files/rename-pattern` |

### Неподтверждённые операции (не классифицированы как алиасы без проверки)

| ID | Путь ( OpenAPI ) | Статус | Примечание |
|---|---|---|---|
| C13 | `GET /api/catalog/deezer/album/{id}` | `unverified` | Существует в OpenAPI, подтверждённого использования фронтендом не найдено |
| C15 | `GET /api/catalog/shazam/track/{id}` | `unverified` | Существует в OpenAPI, подтверждённого использования фронтендом не найдено |
| D14 | `GET /api/library/tracks` | `unverified` | Существует в OpenAPI, зарегистрирован в `api/client.js` `libraryTracks()`, подтверждённого вызова в шаблонах не найдено |

Все перечисленные операции существуют в OpenAPI и зарегистрированы в роутере. Таблица алиасов указывает конкретные используемые UI пути; префикс `/api` сам по себе не определяет, какой алиас использует фронтенд. Неподтверждённые операции требуют отдельной проверки перед классификацией. Зарегистрированный `POST /tags/rename-pattern` вызывается только неиспользуемым методом `api.tags.renamePattern()` и в OpenAPI не описан; в число используемых UI операций не входит.
