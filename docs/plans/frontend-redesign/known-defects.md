# Известные дефекты

Дефекты разделены на четыре группы: **confirmed** (подтверждены тестами/отчётами приёмки), **documented-not-reproduced** (задокументированы, но не воспроизведены в этом аудите), **potential** (потенциальные, выявлены при чтении кода, не подтверждены), **missing checks** (проверки, которые отсутствуют). Дефекты не исправляются. Источники: `../../plans/backlog/external-acceptance.md`, `../../api/divergences.md`, чтение кода.

## Confirmed (подтвержденные)

| ID | Дефект | Проявление | Источник | Связанные API | Severity | Статус |
|---|---|---|---|---|---|---|
| D1 | WCAG 2.2 AA не пройден | Firefox 161 + Orca 46.1: ошибка логина не объявляется screen reader; фокус сбивается при открытии диалога Preflight; Tab выходит за границы диалога; аудит не объявляет завершение сканирования | `../../plans/backlog/external-acceptance.md` | `POST /login`, `POST /downloads/preflight`, `POST /files/audit/refresh` | High | Не исправлен |
| D2 | Глобальный поиск: навигация по вложенным папкам | Результаты поиска не содержат надёжного пути для перехода вложенной папки; переход в некорректный каталог | `../../plans/backlog/external-acceptance.md` | `GET /files/search` | High | Не исправлен |
| D3 | Плеер запрашивает неверный URL стрима для вложенных папок | `GET /api/tracks/{path}/stream` вместо `/api/tracks/{hash}/stream` — получает 404 из вложенной папки | `../../plans/backlog/external-acceptance.md` | `GET /api/tracks/{id}/stream` | High | Не исправлен |
| D4 | Нет индикатора активного сканирования в аудите | Во время активного сканирования библиотеки нет визуального индикатора прогресса | `../../plans/backlog/external-acceptance.md` | `POST /files/audit/refresh`, `GET /files/audit/summary` | Medium | Не исправлен |
| D5 | Масштаб/адаптивность не пройден | Визуальная приёмка на размерах 375×812, 423×919, 1280×800, 1920×1080 не прошла (обрезанные элементы, горизонтальный переполнение) | `../../plans/backlog/external-acceptance.md` | Все экраны | Medium | Не исправлен |
| D6 | `POST /downloads/torrent` возвращает `400 {"status":"error"}` вместо `501` | Стаб торрент-загрузки использует нестандартное тело ответа, не `ErrorResponse`, без разделения отключённой функции и ошибки клиента | `../../api/divergences.md#4` | `POST /downloads/torrent` | Medium | Планируется 501 |
| D7 | `POST /downloads/{id}/retry` для несуществующей задачи возвращает `400` вместо `404` | `RetryJob` возвращает ошибку без `ErrJobNotFound`, поэтому `respondQueueChangeError` даёт 400 | `../../api/divergences.md#5` | `POST /downloads/{id}/retry` | Medium | Не исправлен |
| D8 | `POST /api/radar/artists/{name}/custom-links` для неизвестного артиста возвращает `500` вместо `404` | При обращении по имени без `artist_id` вызывается `scanner.UpdateArtistCustomLinks` → нетипизированная ошибка → 500 | `../../api/divergences.md#7` | `POST /api/radar/artists/{name}/custom-links` | Medium | Не исправлен |
| D9 | `auth.Middleware` 401 возвращает `text/plain` вместо `application/json` `ErrorResponse` | Ошибка авторизации не парсится фронтендом как JSON, клиент ожидает `ErrorResponse` | `../../api/divergences.md#3` | защищённые маршруты, `POST /login` | High | Согласовано, не исправлено |
| D10 | `http.Error` в `LyricsHandler` (400/500) и `StreamAudio`/`StreamTrack` (400/403/404) — `text/plain` | Тела ошибок не `application/json` `ErrorResponse` | `../../api/divergences.md#3` | `POST/GET/DELETE /lyrics*`, `GET /files/stream`, `/api/stream`, `/api/tracks/{id}/stream` | Medium | Согласовано, не исправлено |
| D11 | Sandbox обход возвращает `404` вместо `403` на стриминге | `ResolvePath` оборачивает `ErrPathTraversal` через `%v`, теряя тип ошибки; `ResolveTrack` возвращает `ErrTrackNotFound` | `../../api/divergences.md#1` | `GET /files/stream`, `/api/stream`, `/api/tracks/{id}/stream`, `/api/library/stream/{id}/chunks*` | High | Не исправлен |
| D12 | Инверсия `404`/`500` в аудите (путь и песочница) | `BackfillAlbumCover` и `CatalogMatchAlbumDetails` оборачивают любую ошибку `Resolve` в `ErrFolderNotFound` (404); `FixTagIssue` при ошибке без `ErrPathTraversal` отдаёт `ErrFileNotFound` (404); отсутствующий файл внутри `MUSIC_DIR` даёт нетипизированную 500 | `../../api/divergences.md#2` | Все `POST /files/audit/fix-*`, `GET /files/audit/invalid-paths`, и др. | High | Не исправлен |

## Documented-not-reproduced (задокументированы, не воспроизведены в этом аудите)

| ID | Дефект | Описание | Источник | Примечание |
|---|---|---|---|---|
| — | (нет активных дефектов в этой группе) | Все задокументированные дефекты данной группы либо закрыты, либо перенесены в другие категории | — | DNR-1 (дублирующая регистрация MusicBrainz callback) закрыт Issue #32 и удалён из `TagEditorModule.RegisterRoutes` |

## Resolved / закрытые дефекты (не актуальны)

| ID | Дефект | Причина закрытия | Источник |
|---|---|---|---|
| DNR-1 | Дублирующая регистрация `GET /api/auth/musicbrainz/callback` | Удалена из `TagEditorModule.RegisterRoutes`; в `router.go` сохранён единственный публичный `GET /callback` | `../../api/divergences.md#6`, Issue #32 |

## Potential (потенциальные, выявлены при чтении кода, не подтверждены)

| ID | Дефект | Обоснование | Код | Связанные API |
|---|---|---|---|---|
| P1 | Невозможно отменить загрузку во время pre-flight | Если пользователь закрывает модалку pre-flight после запуска `POST /downloads/preflight`, задача может быть не отменена | `preflight.js` | `POST /downloads/preflight` |
| P2 | `queue_manager.js` не обрабатывает частичное обновление задач корректно | `Object.assign(this.jobs[i], fresh)` может оставить старые поля, если структура задачи изменилась | `queue_manager.js:132-138` | `GET /downloads` |
| P3 | `puddletag_workstation.js` не очищает `dirtyIndices` при смене пути без сохранения | Переход в другую папку с несохранёнными изменениями может привести к потере правок без подтверждения | `puddletag_workstation.js:284-342` (`beforeunload` есть, но смена пути без очистки) | `GET /files?path=` |
| P4 | `censorship.js` опрашивает API каждые 3 с только когда вкладка видима | При неактивной вкладке прогресс цензуры не обновляется, пользователь может не заметить завершение | `censorship.js:71-80` | `GET /api/audit/censorship/…` |
| P5 | `lyrics_modal.js` сохраняет текст с `track_path` вместо `path` | API ожидает `path` или `track_path`; модалка отправляет `track_path`, рабочий процесс может отличаться от `api/client.js` | `lyrics_modal.js:175-183` | `POST /lyrics` |
| P6 | `header_search.js` не отменяет предыдущий поисковый запрос | Быстрый ввод может привести к состоянию гонки между ответами разных запросов | `header_search.js:19-41` | `GET /files/search` |
| P7 | `radar.js` `saveCustomLinks()` отправляет `links` как объект, а API ожидает отдельные поля | `api/client.js:222` `customLinks(name, links)` отправляет `{ links }`, но шаблон `radar.js:302` отправляет `{ artist_id, alias, deezer_id, musicbrainz_id, yandex_id }` напрямую через `raw()` | `radar.js:299-319` | `POST /api/radar/artists/{name}/custom-links` |

## Missing checks (проверки, которые отсутствуют)

| ID | Отсутствующая проверка | Область | Обоснование |
|---|---|---|---|
| M1 | Фронтенд-тесты для Alpine-компонентов | Все модули JS | Нет тестов для `downloaderComponent`, `puddletagWorkstationComponent`, `libraryAuditComponent` и др. |
| M3 | Тесты роутера для 13 непокрытых OpenAPI операций | Роутер API | `POST /downloads/clear-completed`, `GET /lyrics/search`, censorship, массовые исправления аудита — не покрыты `contract_group*.test.go` |
| M4 | Полное E2E-покрытие сценариев загрузки и редактирования тегов | Загрузчик и редактор тегов | `scripts/playwright/audit.spec.ts` проверяет наличие формы загрузки и отдельные сценарии аудита; `scripts/playwright/player.spec.ts` проверяет плеер. Сквозная загрузка и сохранение тегов этими тестами не покрыты |
| M5 | Тесты локализации/а11y (WCAG 2.2 AA) | Фронтенд | Подтверждено как не пройденное в `../../plans/backlog/external-acceptance.md`; нет регрессионных тестов |
| M6 | Тесты мобильных viewport (375×812, 423×919, 1280×800, 1920×1080) | Фронтенд | Требуются по `MOB-04`; нет автоматизированных скриншотных тестов |
| M8 | Тесты ошибок сети (offline, timeout) | Все API-клиенты | `api/client.js` не имеет тестов поведения при разрыве соединения |

## Отсутствующее, что не является дефектом (умышленно)

| Функция | Статус | Примечание |
|---|---|---|
| Экран настроек UI | Отсутствует | Конфигурация через `.env` только, по設計 |
| SSE/WebSocket | Отсутствует | Только опрос (polling), по設計 |
| localStorage для auth | Отсутствует | Только сессия cookie, по設計 |
| `package.json` / npm в legacy | Отсутствует | Для целевого frontend pnpm и сборка разрешены до выпуска; production runtime остаётся без Node.js, по AGENTS.md §2.1 |
| Docker | Дополнительный Compose путь — KEX-41 | Штатный деплой через systemd сохраняется |
| Вшивание текстов в ID3 | Отсутствует | Только внешние `.lrc`/`.txt`, по AGENTS.md §2.4 |
