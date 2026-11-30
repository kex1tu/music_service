# Сверка HTTP-контрактов

Требование: `API-01` (связанные: `SEC-01`, `SEC-02`, `SEC-03`, `DL-01`..`DL-10`, `LIB-01`..`LIB-10`, `AUD-01`..`AUD-04`, `PLAY-01`, `PLAY-02`, `RADAR-01`, `RADAR-02`).

База проверки: коммит `2220e82` на ветке `fix-docs` (отдельное рабочее дерево, ветка `api-contracts`).

## Исходная инвентаризация

- При том же наборе модулей, что использует `cmd/server/main.go` (`DownloaderModule`, `AuditModule`, `TagEditorModule`, `FileManagerModule`, `RadarModule`, `AuthHandler`, `TagHandler`, `LyricsHandler`, `RadarHandler`), спецификация содержит **214 путей** и **229 операций** (157 `route-only`, 72 перенесённых; `/` и `/static/*` исключены по правилам `docs/api/README.md`).

## Сводка проверки по группам

| Группа | Область | Операций | Статус | Проверки |
|---|---|---|---|---|
| 1 | Авторизация, OAuth и загрузки (`route-only`) | 22 | Проверено | `TestContract_Group1_AuthAndMusicBrainzOAuth`, `TestContract_Group1_DownloadsRouteOnly`, `TestOpenAPIRoutes` |
| 2 | Файлы, теги, пакетное редактирование и стриминг (`route-only`) | 38 | Проверено | `TestContract_Group2_FilesStreamAndConfirmRedownload`, `TestContract_Group2_TagsPuddletagAndDeezer`, `TestOpenAPIRoutes` |
| 3 | Аудит медиатеки (`route-only`) | 84 | Проверено | `TestContract_Group3_AuditRouteOnlyAndAliases`, `TestOpenAPIRoutes` |
| 4 | Радар и каталоги (`route-only`) | 13 | Проверено | `TestContract_Group4_RadarAndCatalog`, `TestOpenAPIRoutes` |
| 5 | Перенесённые схемы и контракты | 72 | Проверено | `TestContract_Group5_SystemAuthAndDownloads`, `TestContract_Group5_FilesTracksLyricsTagsAndAudit`, `TestContract_ReviewFixes_ContractsAndTrailingSlash`, `TestOpenAPIRoutes` |

### Группа 1 (22 операции)

- `auth.yaml` (4): `GET /api/auth/musicbrainz/callback` (фактически публичный маршрут без `authMiddleware`: в Chi верхнеуровневый `r.Get` сохраняет приоритет над повторной регистрацией внутри группы `TagEditorModule`, возвращает `403` без валидного `state`, `400 text/html` при ошибке, `200 text/html` при успехе), `GET /api/auth/musicbrainz/login`, `GET /api/auth/musicbrainz/status`, `POST /api/auth/musicbrainz/disconnect`.
- `downloads-1.yaml`, `downloads-2.yaml` (18): `backfill/bind-source`, `candidates`, `release-candidates`, `release-candidates/parse-url`, `releases/switch-source`, `soundcloud/search`, `tracks/{trackId}/switch-version|bind-source` (все алиасы `/downloads/*` и `/api/downloads/*` объединены через `$ref`), `POST /downloads/retry-failed`, `POST /downloads/torrent` (в `2220e82` всегда `400`: multipart-валидация и заглушка отключённого BitTorrent-режима).

### Группа 2 (38 операций)

- `files.yaml` (11): `/api/files*` сведены через `$ref` к `/files*`, добавлены `POST /files|api/files/redownload/{jobID}/confirm`, `POST /files|api/files/rename`, `POST /files/reorganize`, `POST /files/rename-pattern`, `GET /files/stream`.
- `stream.yaml` (3): `GET /api/stream` (алиас `/files/stream`), `GET /api/library/stream/{id}/chunks` (алиас `/api/tracks/{id}/stream`) и wildcard `GET /api/library/stream/{id}/chunks/*` (`x-chi-path`). Зафиксировано расхождение по `SEC-01`/`API-01`: `ResolvePath`/`ResolveTrack` возвращают `404` вместо `403` при traversal на стриминге.
- `puddletag.yaml` (4): `POST /puddletag|api/puddletag/batch` и 4-сторонний алиас `rename-pattern` (`/files/rename-pattern`, `/api/tags/rename-pattern`, `/puddletag/rename-pattern`, `/api/puddletag/rename-pattern`).
- `tags.yaml` (20): `/api/tags*` сведены через `$ref` к `/tags*`, разделены path- и query-варианты Deezer details (`{id}` vs `?id=`).

### Группа 3 (84 операции)

- `audit-1.yaml` .. `audit-5.yaml`: все 84 `route-only` операции аудита сведены к 44 каноническим обработчикам через `$ref` в `openapi.yaml` (`/api/audit/*`, `/api/library/audit/*`, `/duplicates/*`, `/api/duplicates/*`, `/backfill/*`, `/tags/audit/*`), проверены `HEAD .../censorship-items/{itemID}/audio`, `artist-conflicts`, дубликаты, бэкфилл обложек и метаданных, жанры, Navidrome, исправление и сверка тегов.
- Наблюдаемое поведение в `2220e82`: в `FixTagIssue`, `BackfillAlbumCover` и `CatalogMatchAlbumDetails` проверка отсутствующего пути внутри песочницы возвращает `500` (`os.ErrNotExist` / ошибка провайдера), тогда как `404` возвращается при ошибке `PathSandbox.Resolve` (не traversal).

### Группа 4 (13 операций)

- `radar.yaml` (9): `GET /api/radar/feed` (`page<1 -> 1`, `limit<=0 -> 30`), `GET /api/radar/unread-count`, `GET /api/radar/artists`, `GET /api/radar/artists/{name}/discography`, `POST /api/radar/artists/{name}/custom-links` (при поиске только по `name` неизвестный артист даёт `500`, по отсутствующему `artist_id` — `404`), `POST /api/radar/scan` (`ScanArtistResult` или `{status:"started"}`), `GET /api/radar/progress`, `POST /api/radar/cancel`, `POST /api/radar/releases/{id}/status`.
- `catalog.yaml` (4): `GET /api/catalog/search`, `GET /api/catalog/deezer/album/{id}`, `GET /api/catalog/musicbrainz/release/{id}`, `GET /api/catalog/shazam/track/{id}` (фактически возвращает `CatalogReleaseDetails` с одной дорожкой; `audio_path` traversal даёт `403`, отсутствующий файл — `404`, пустой `id`/`query` — `500`). Все 157 `route-only` закрыты.

### Группа 5 (72 перенесённые операции и старые схемы)

- `system.yaml`, `auth.yaml` (5): сверены `/api/health` (`GET`/`HEAD`), `/api/auth/login` (`400`/`401` как `text/plain` с JSON-строкой), `/api/auth/logout`, `/api/auth/me`.
- `downloads-controls.yaml`, `downloads-1.yaml`, `downloads-2.yaml` (15): исправлены `DownloadJob.yaml` (`album_title`, `artist_name`, `current_step`, строковые даты вместо integer), `QueueSummary.yaml` (фактические поля `active_jobs`, `queued_jobs`, `completed_jobs`, `error_jobs`, `total_tracks`, `completed_tracks`, `overall_progress`, `is_paused`), `CreateDownloadRequest.yaml`; добавлены схемы `BatchJobResponse`, `DownloadTracksResponse`, `DeleteJobResponse`, `ClearDownloadsResponse`, `QueuePauseResponse`; исправлены `401` на `text/plain`, `RetryJob` (`400` для неизвестного ID в `queue.go`), `DeleteJob` (`200` идемпотентно), `GetDiscography` (`451` Яндекс Музыки).
- `files.yaml`, `tracks.yaml`, `stream.yaml`, `lyrics.yaml`, `tags.yaml` (19): добавлены схемы `tracks_lyrics.yaml`, поля `GET /api/tracks/{id}/metadata|cover|stream` (с `200`/`206`/`404`/`416`), форматы ошибок `LyricsHandler` (`text/plain`), `PUT/POST /tags/batch`, `TrackTags.lyrics_path`.
- `audit-1.yaml`, `audit-2.yaml`, `audit-4.yaml`, `audit-5.yaml` (27): добавлены `IncompleteAlbumCatalogMatchReport`, `CensorshipRun`, `CensorshipItem`, заполнены все 20 операций `files-audit-*` и уточнены коды `401 text/plain`/`503` для аудита цензуры.

## Приёмка и уровень доказательства

- **Маршруты и CI:** `CheckOpenAPI` и `TestOpenAPIRoutes` проверяют все **214 путей / 229 операций** (124 уникальных канонических пары «метод + обработчик» с учётом `$ref`-алиасов) на регистрацию в роутере, отсутствие `x-contract-status: route-only` и наличие ответов (форму тела CI-проверка не сравнивает — она сверена по коду и HTTP-тестам).
- **Дополнительные проверки по ревью:** исправлены `POST /files|api/files/redownload` (`target_url`, `choose_source`, необязательный `source_url`), потоковые MIME-типы `audio/flac|ogg|opus|mp4` на `/api/tracks/{id}/stream` и `/api/library/stream/{id}/chunks*`, `image/webp` для `GET /tags|api/tags/cover`, условная обязательность `BatchSaveTagsRequest.yaml`; проверены trailing-slash URL (`/files/`, `/api/files/`, `/tags/`, `/api/tags/`, `/lyrics/`, `/downloads/`, `/duplicates/`, `/api/duplicates/`, `/tags/audit/` — `200`/`400`/`404` по контракту; `/api/downloads/` — `404` в роутере) и авторизованные вызовы `POST /api/audit/fix-all-paths`, `POST /api/audit/missing-lyrics/fetch-all` (`TestContract_ReviewFixes_ContractsAndTrailingSlash`).
- **Охвачено живым HTTP-вызовом через роутер:** **111 из 124** канонических обработчиков (для `$ref`-алиасов проверено совпадение обработчика в роутере и отказ `401` без сессии).
- **Проверены только по коду обработчика/сервиса, роутеру и отказу `401` (без отдельного authenticated HTTP-вызова в `contract_*_test.go`, **13 канонических обработчиков / 28 операций с алиасами**):**
  - Цензура (`audit-1.yaml`): `POST /api/audit/censorship-items/{itemID}/decision`, `POST .../relink`, `POST /api/audit/censorship/{runID}/{action}`, `GET /api/audit/censorship/{runID}/items` (и их `/files/audit/...` алиасы; логика проверяется модульными тестами `internal/features/audit`).
  - Аудит (`audit-4.yaml`, `audit-5.yaml`): `POST /api/audit/fix-path`, `POST .../incomplete-albums/download-missing`, `POST .../missing-covers/backfill-all`, `POST /api/audit/reorganize`, `POST .../tag-issues/fix-all`, `fix-safe`, `fix-selected` (и их алиасы под `/files/audit/*`, `/backfill/*`, `/tags/audit/*`).
  - Загрузки и тексты (`downloads-controls.yaml`, `lyrics.yaml`): `POST /downloads/clear-completed` (разделяет обработчик `ClearCompleted` с проверенным `DELETE /downloads/completed`), `GET /lyrics/search`.
- Выявленные расхождения с требованиями занесены в [отдельную задачу бэклога](../../plans/backlog/api-contract-divergences.md) без изменения логики приложения.

[Спецификация](../../api/openapi/openapi.yaml) | [Обзор API](../../api/README.md)
