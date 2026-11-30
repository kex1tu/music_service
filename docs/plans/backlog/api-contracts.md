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
| 3 | Аудит медиатеки (`route-only`) | 84 | Ожидает | — |
| 4 | Радар и каталоги (`route-only`) | 13 | Ожидает | — |
| 5 | Перенесённые схемы и контракты | 72 | Ожидает | — |

### Группа 1 (22 операции)

- `auth.yaml` (4): `GET /api/auth/musicbrainz/callback` (фактически публичный маршрут без `authMiddleware`: в Chi верхнеуровневый `r.Get` сохраняет приоритет над повторной регистрацией внутри группы `TagEditorModule`, возвращает `403` без валидного `state`, `400 text/html` при ошибке, `200 text/html` при успехе), `GET /api/auth/musicbrainz/login`, `GET /api/auth/musicbrainz/status`, `POST /api/auth/musicbrainz/disconnect`.
- `downloads-1.yaml`, `downloads-2.yaml` (18): `backfill/bind-source`, `candidates`, `release-candidates`, `release-candidates/parse-url`, `releases/switch-source`, `soundcloud/search`, `tracks/{trackId}/switch-version|bind-source` (все алиасы `/downloads/*` и `/api/downloads/*` объединены через `$ref`), `POST /downloads/retry-failed`, `POST /downloads/torrent` (в `2220e82` всегда `400`: multipart-валидация и заглушка отключённого BitTorrent-режима).

### Группа 2 (38 операций)

- `files.yaml` (11): `/api/files*` сведены через `$ref` к `/files*`, добавлены `POST /files|api/files/redownload/{jobID}/confirm`, `POST /files|api/files/rename`, `POST /files/reorganize`, `POST /files/rename-pattern`, `GET /files/stream`.
- `stream.yaml` (3): `GET /api/stream` (алиас `/files/stream`), `GET /api/library/stream/{id}/chunks` (алиас `/api/tracks/{id}/stream`) и wildcard `GET /api/library/stream/{id}/chunks/*` (`x-chi-path`). Зафиксировано расхождение по `SEC-01`/`API-01`: `ResolvePath`/`ResolveTrack` возвращают `404` вместо `403` при traversal на стриминге.
- `puddletag.yaml` (4): `POST /puddletag|api/puddletag/batch` и 4-сторонний алиас `rename-pattern` (`/files/rename-pattern`, `/api/tags/rename-pattern`, `/puddletag/rename-pattern`, `/api/puddletag/rename-pattern`).
- `tags.yaml` (20): `/api/tags*` сведены через `$ref` к `/tags*`, разделены path- и query-варианты Deezer details (`{id}` vs `?id=`).

[Спецификация](../../api/openapi/openapi.yaml)
