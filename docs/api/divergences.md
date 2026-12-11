# Разбор расхождений HTTP API (база `2220e82`)

Документ фиксирует историческое состояние базового коммита: KEX-38 удалил `/files/stream` и Player API `/api/tracks/{id}/*`, `/api/library/stream/*`. Для текущих маршрутов сверяйтесь с OpenAPI.

По итогам сверки спецификации OpenAPI (`API-01`) зафиксированы семь расхождений между фактическим поведением обработчиков в коммите `2220e82` и принятыми требованиями. На уровне спецификации OpenAPI описано фактическое поведение, а изменения продукта вынесены в отдельные задачи бэклога.

## 1. Обход песочницы на стриминге возвращает `404` вместо `403`

- **Основание в требованиях:** `SEC-01` (попытки обхода файловой песочницы отклоняются отказом в доступе), `API-01` (корректные коды ошибок).
- **Наблюдаемое поведение:** `filemanager.Service.ResolvePath` оборачивает ошибки `musicSandbox.Resolve` (включая `sandbox.ErrPathTraversal`) через `%v`, теряя исходную ошибку для `errors.Is`, а `ResolveTrack` возвращает `ErrTrackNotFound` на любую ошибку разрешения. В результате `StreamAudio` и `StreamTrack` на `GET /files/stream`, `/api/stream`, `/api/tracks/{id}/stream`, `/api/library/stream/{id}/chunks*` отдают `404` вместо `403`.
- **Задача:** [Ошибки статусов API](../plans/backlog/api-error-statuses.md).

## 2. Инверсия `404` и `500` для пути и песочницы в аудите

- **Основание в требованиях:** `SEC-01` (выход за пределы корня отклоняется отказом в доступе), `AUD-02`, `API-01` (различимые коды отсутствия ресурса и сбоя).
- **Наблюдаемое поведение:** в `internal/features/audit/` методы `BackfillAlbumCover` (`covers.go`) и `CatalogMatchAlbumDetails` (`catalog_tags.go`) оборачивают любую ошибку `musicSandbox.Resolve` в `ErrFolderNotFound` (`404`), а `FixTagIssue` (`tag_issues.go`) при ошибке `Resolve` без `ErrPathTraversal` отдаёт `ErrFileNotFound` (`404`). Отсутствующий внутри `MUSIC_DIR` файл или каталог при последующем чтении (`os.ErrNotExist`) приводит к нетипизированной ошибке (`500`).
- **Задача:** [Ошибки статусов API](../plans/backlog/api-error-statuses.md).

## 3. Предложение: унификация JSON-ошибок вместо `text/plain` (`http.Error`)

- **Основание в требованиях:** `API-01` (документированные формы и тела ошибок), `SYS-05` (общие HTTP-хелперы).
- **Наблюдаемое поведение:** `auth.Middleware` (`401`), `AuthHandler.Login` (`400`/`401`), `LyricsHandler` (`400`/`500`, кроме ветки `500` в `SaveLyrics`) и `StreamAudio`/`StreamTrack` (`400`/`403`/`404`) вызывают `http.Error` с JSON-строкой, из-за чего заголовок ответа — `text/plain; charset=utf-8`, а не `application/json` (`ErrorResponse`).
- **Статус решения:** перевод JSON-ошибок API на `httputil.RespondError` (`application/json`, `ErrorResponse`, кроме HTML-ответов вроде OAuth callback) **согласован владельцем** и включён в задачу по статусам с одновременным обновлением обработчиков, тестов и `OpenAPI`.
- **Задача:** [Ошибки статусов API](../plans/backlog/api-error-statuses.md).

## 4. Multipart-загрузка `.torrent` (`POST /downloads/torrent`)

- **Основание в требованиях:** `DL-01` (поддерживаемые типы входных данных), `SYS-02` (опциональный торрент-режим с `aria2c`), `API-01` (формы multipart, коды и тела ошибок).
- **Наблюдаемое поведение:** `downloader.Module.UploadTorrent` проверяет multipart-форму и расширение `.torrent`, затем всегда отвечает `400 {"status":"error","message":"..."}` — нестандартным телом, отличным от `ErrorResponse`, и без разделения отключённой функции и ошибки клиента.
- **Решение и задача:** владельцем согласован Вариант 1 — поддержка `.torrent` пока не планируется; заглушку перевести на `501 Not Implemented` (либо `503`) в формате `ErrorResponse` вместо `400 {"status":"error",...}`. См. [загрузку .torrent](../plans/backlog/torrent-upload.md).

## 5. Повтор несуществующей задачи `POST /downloads/{id}/retry` даёт `400` вместо `404`

- **Основание в требованиях:** `DL-08` (управление и повтор задач очереди), `API-01` (единообразное `404` для неизвестного `{id}` ресурса очереди).
- **Наблюдаемое поведение:** `downloader.Service.RetryJob` (`internal/features/downloader/queue.go`) при `!ok` возвращает `fmt.Errorf("задача %s не найдена", jobID)` без `ErrJobNotFound`, из-за чего `respondQueueChangeError` возвращает `400` вместо `404`.
- **Задача:** [Ошибки статусов API](../plans/backlog/api-error-statuses.md).

## 6. Дублирующая регистрация `GET /api/auth/musicbrainz/callback` (закрыто)

- **Основание в требованиях:** `SEC-03` (публичный OAuth-колбэк со state-защитой, т.к. `SameSite=Strict` cookie может отсутствовать при внешнем редиректе), `API-01` и `SYS-05` (однозначная регистрация маршрутов).
- **Было в `2220e82`:** `GET /api/auth/musicbrainz/callback` был зарегистрирован и на верхнем уровне `internal/api/router.go` (публично), и внутри группы `authMiddleware` в `TagEditorModule.RegisterRoutes` (`internal/features/tageditor/feature.go`).
- **Статус:** **закрыто** (Issue [#32](https://github.com/kex1tu/music_service/issues/32), ветка `fix/musicbrainz-oauth-callback`). Дублирующая регистрация `GET /callback` удалена из `TagEditorModule.RegisterRoutes`; в `internal/api/router.go` сохранены единственный публичный `GET /api/auth/musicbrainz/callback` и `GET /?code=...`, а `/login`, `/status`, `/disconnect` оставлены под `authMiddleware`.

## 7. Неизвестный артист в `POST /api/radar/artists/{name}/custom-links` даёт `500` вместо `404`

- **Основание в требованиях:** `RADAR-01` (настройка пользовательских ссылок артиста), `API-01` (возврат `404` для отсутствующего ресурса, как уже реализовано при `sql.ErrNoRows` в `radar/handlers.go`).
- **Наблюдаемое поведение:** при переданном несуществующем `artist_id` обработчик возвращает `404` (`sql.ErrNoRows`), но при обращении только по `{name}` без `artist_id` вызов идёт через `scanner.UpdateArtistCustomLinks` → `db.UpdateArtistCustomLinks`, который возвращает нетипизированную ошибку и приводит к ответу `500`.
- **Задача:** [Ошибки статусов API](../plans/backlog/api-error-statuses.md).
