# Карта состояния фронтенда

Разделяет серверное состояние (хранится на бэкенде: SQLite WAL + файловая система `MUSIC_DIR` + ID3-теги) от локального UI-состояния (в памяти браузера, Alpine stores, localStorage). Источники: `web/static/js/store/`, `web/static/js/player.js`, `web/static/js/puddletag/puddletag_workstation.js`, `web/static/js/audit/library_audit.js`, `web/static/js/radar/radar.js`.

## 1. Серверное состояние (истина на бэкенде)

| Область | Хранилище | Формат | Операции фронтенда | API |
|---|---|---|---|---|
| Очередь загрузок и задачи | SQLite WAL | `download_jobs`, `download_tracks` | CRUD, опрос прогресса | `GET/POST/DELETE /downloads/*` |
| Индекс медиатеки | SQLite WAL | треки, альбомы, артисты, пути | чтение, поиск, навигация | `GET /files`, `GET /files/search`, `GET /api/library/tracks` |
| ID3-теги в файлах | `MUSIC_DIR` (файлы MP3) | ID3v2.4 UTF-8 | чтение, запись, пакетное сохранение | `GET/POST /tags*`, `POST /tags/batch` |
| Тексты песен | `MUSIC_DIR` (файлы `.lrc`/`.txt` рядом с MP3) | plain text | чтение, поиск, сохранение, удаление | `GET/POST/DELETE /lyrics*` |
| Обложки | `MUSIC_DIR` (cover.jpg, APIC в ID3) | JPEG/PNG/WebP | чтение, поиск, загрузка | `GET /tags/cover*`, `GET /tags/covers/search` |
| Результаты аудита | SQLite WAL | runs, items, решения, квоты | чтение, сохранение решений | `GET/POST /files/audit/*` |
| Радар (артисты, релизы, ссылки) | SQLite WAL | отслеживаемые артисты, custom links | чтение, сканирование, статусы | `GET/POST /api/radar/*` |
| Сессии аутентификации | Cookie HMAC-SHA256 (httpOnly, SameSite=Strict) | токен сессии | проверка, вход, выход | `POST /login`, `POST /logout`, `GET /api/auth/me` |
| Временные загрузки | `tmp_downloads/{job_id}/` | MP3, обложки, метаданные | чтение до принятия, перенос в `MUSIC_DIR` | `DELETE /downloads/{id}?imported=true` |

Сервер — единственный источник истины. Фронтенд не кэширует серверное состояние надолго; опросы (polling) используются для синхронизации.

## 2. Локальное UI-состояние (в памяти браузера)

### Global Alpine store `app` (`web/static/js/store/app_store.js`)

| Поле | Тип | Назначение | Источник | Persistence |
|---|---|---|---|---|
| `user` | `string\|null` | Имя_auth пользователя | `GET /api/auth/me` | Нет (сессия cookie) |
| `activeTab` | `string` | Активная вкладка (`downloader`, `files`, `audit`, `radar`, `player`) | Навигация | Нет |
| `activeModal` | `string\|null` | Открытое модальное окно (`tag_editor`, `lyrics`, `login`, `redownload_replace`) | UI события | Нет |
| `toasts[]` | `array` | Уведомления (type: info/success/error/warning) | `toast()`, `showToast()` | Нет (ttl 4000 мс) |
| `currentJobId` | `string\|null` | ID текущей задачи загрузки | `POST /downloads` ответ | Нет |
| `isDesktopLayout` | `boolean` | `window.matchMedia('(min-width: 768px)')` | ResizeObserver | Нет |
| `tagEditorData` | `object\|null` | Данные для открытия редактора тегов | `openTagEditor()` | Нет |
| `deleteConfirmData` | `object\|null` | Данные подтверждения удаления | UI | Нет |
| `redownloadConfirmData` | `object\|null` | Данные подтверждения repeated download | UI | Нет |
| `redownloadReplacement` | `object\|null` | Дорожки для подтверждения замены | `openRedownloadReplacement()` | Нет |
| `queue` | `QueueManager` | Компонент очереди | `createQueueManager()` | Нет |

### Store `queue` / `queueManager` (`web/static/js/store/queue_manager.js`)

| Поле | Тип | Назначение | Источник | Persistence |
|---|---|---|---|---|
| `summary` | `object` | `active_jobs`, `queued_jobs`, `completed_jobs`, `error_jobs`, `total_tracks`, `completed_tracks`, `overall_progress`, `is_paused` | `GET /downloads/queue/summary` | Нет |
| `jobs[]` | `array` | Список задач со статусами (`QUEUED`, `RESOLVING`, `WAITING_SOURCE`, `DOWNLOADING`, `CONVERTING`, `TAGGING`, `READY`, `PARTIAL_READY`, `ERROR`, `CANCELLED`) | `GET /downloads` | Нет |
| `pollTimeout` | `timerID` | Таймер опроса | `setTimeout` | Нет |
| `isOpen` | `boolean` | Открыт ли ящик очереди | UI | Нет |

### Store `player` (`web/static/js/store/app_store.js` + `web/static/js/player.js`)

| Поле | Тип | Назначение | Источник | Persistence |
|---|---|---|---|---|
| `currentTrack` | `object\|null` | Текущий трек для воспроизведения | `playTrack()` | Нет |
| `playlist[]` | `array` | Очередь воспроизведения (Tape Rack) | `playTrack()` | Нет |
| `currentIndex` | `number` | Индекс текущего трека в плейлисте | `playTrack()` | Нет |
| `isPlaying` | `boolean` | Состояние воспроизведения | `togglePlay()` | Нет |
| `isLoading` | `boolean` | Загрузка аудио | `beginPlayback()` | Нет |
| `currentTime` | `number` | Текущее время воспроизведения | аудио элемент | Нет |
| `duration` | `number` | Длительность трека | аудио элемент | Нет |
| `volume` | `number` (0–1) | Уровень громкости | `setVolume()` | **Да** `mm_player_volume` |
| `isMuted` | `boolean` | Глушение звука | `toggleMute()` | Нет |
| `isVisible` | `boolean` | Видимость плеера | UI | Нет |
| `loopMode` | `'none'\|'all'\|'one'` | Режим повтора | `toggleLoop()` | Нет |
| `isShuffle` | `boolean` | Перемешивание | `toggleShuffle()` | Нет |
| `centerDeckMode` | `'spectrum'\|'lyrics'\|'specs'` | Режим центральной панели | `setCenterDeckMode()` | Нет |
| `lyricsLines[]` | `array` | Строки синхронизированного текста | `loadLyrics()` | Нет |
| `currentLyricIndex` | `number` | Индекс текущей строки текста | `updateCurrentLyricIndex()` | Нет |
| `lyricsKind` | `'lrc'\|'txt'\|'none'` | Тип текста | `loadLyrics()` | Нет |
| `lyricsLoading` / `lyricsError` | `boolean\|string` | Состояние загрузки текста | `loadLyrics()` | Нет |
| `autoScrollLyrics` | `boolean` | Автопрокрутка текста | UI | Нет |
| `techSpecs` | `object` | Технические характеристики аудио | `fetchTrackSpecs()` | Нет |

### Store `radar` (`web/static/js/radar/radar.js`)

| Поле | Тип | Назначение | Источник | Persistence |
|---|---|---|---|---|
| `activeSubTab` | `'feed'\|'artists'` | Вкладка радара | UI | Нет |
| `feedItems[]` | `array` | Лента релизов | `GET /api/radar/feed` | Нет |
| `feedTotal` / `feedPage` / `feedLimit` | `number` | Пагинация ленты | `fetchFeed()` | Нет |
| `feedType` / `feedSearch` | `string` | Фильтр и поиск ленты | UI | Нет |
| `unreadCount` | `number` | Количество непрочитанных | `GET /api/radar/unread-count` | Нет |
| `artists[]` | `array` | Отслеживаемые артисты | `GET /api/radar/artists` | Нет |
| `artistsTotal` / `artistsSearch` | `number\|string` | Пагинация и поиск артистов | `fetchArtists()` | Нет |
| `progress` | `object` | Прогресс сканирования (`is_running`, `current_index`, `total_artists`, `current_artist`, `new_releases_found`, `last_error`) | `GET /api/radar/progress` | Нет |
| `pollTimer` | `timerID` | Таймер опроса прогресса | `setInterval` 1.2 с | Нет |
| `isDiscographyModalOpen` / `selectedArtist` | `boolean\|string` | Модалка дискографии | UI | Нет |
| `discographyReleases[]` | `array` | Релизы артиста | `GET /api/radar/artists/{name}/discography` | Нет |
| `customAlias` / `customDeezerId` / `customMbId` / `customYandexId` | `string` | Пользовательские ссылки артиста | UI ввод | Нет (сохраняются на сервер через `POST /api/radar/artists/{name}/custom-links`) |

### Store `preflight` (`web/static/js/downloader/preflight.js`)

| Поле | Тип | Назначение | Источник | Persistence |
|---|---|---|---|---|
| `isOpen` / `isLoading` / `isStartingDownload` | `boolean` | Состояние модалки предпросмотра | UI | Нет |
| `url` / `source` | `string` | URL и источник загрузки | UI | Нет |
| `preflightId` | `string` | ID предпроверки | `POST /downloads/preflight` | Нет |
| `release` | `object` | Информация о релизе | `POST /downloads/preflight` | Нет |
| `tracks[]` | `array` | Треки предпросмотра со статусами | `POST /downloads/preflight` | Нет |
| `summary` | `object` | Сводка предпроверки | `POST /downloads/preflight` | Нет |
| `selectedIndices{}` | `object` | Выбранные треки (index → true) | UI | Нет |
| `hideExisting320k` | `boolean` | Фильтр существующих высококачественных | UI | Нет |

### Store `app.censorship` (`web/static/js/audit/censorship.js`)

Динамически подмешивается в store `app` как `app.censorship`. Поля: `runs[]`, `items[]`, `providers[]`, `provider`, `path`, `runId`, `filter`, `offset`, `busy`, `error`, `poll`, `generation`, `drafts{}`, `audioIssues{}`, `quota[]`, `active`, `visible`, `nextCursor`, `loadedOlder`, `editAudio`, `decisions{}`, `labels{}`, `states{}`, `kinds{}`.

Источник: `GET/POST /api/audit/censorship*`. Persistence: нет.

### Store `queue` (алиас `app.queue`) — то же что `queueManager`.

## 3. LocalStorage

| Ключ | Назначение | Компонент | Формат |
|---|---|---|---|
| `mm_grid_density` | Плотность сетки таблицы (`normal` и др.) | `workstation_grid.js` `setGridDensity()` | строка |
| `mm_col_widths` | Ширины колонок сетки | `workstation_grid.js` `saveColWidths()` | JSON объект |
| `mm_player_volume` | Уровень громкости плеера (0–1) | `player.js` `setVolume()` | строка числа |

SessionStorage не используется. IndexedDB не используется. Cookies только сессия аутентификации (httpOnly, недоступны JS).

## 4. Глобальные JS-функции и модули

| Имя | Тип | Определение | Назначение |
|---|---|---|---|
| `window.api` | объект | `web/static/js/api/client.js` | Единый API-клиент |
| `window.api.raw(url, options)` | метод | `client.js:17` | Базовый `fetch` с куками и обработкой 401 |
| `window.api.request(url, options)` | метод | `client.js:25` | JSON-обёртка над `raw` |
| `window.api.auth.*` | методы | `client.js:98-104` | Auth: me, login, logout, musicbrainz |
| `window.api.downloader.*` | методы | `client.js:107-129` | Загрузки: list, get, create, batch, delete, retry, tracks, queueSummary, clearCompleted, pause, resume, retryFailed, discography, uploadTorrent, и др. |
| `window.api.tags.*` | методы | `client.js:132-153` | Теги: get, save, batchSave, recognizeAudio, getCover, searchCovers, renamePattern, deezer* |
| `window.api.catalog.*` | методы | `client.js:156-161` | Каталог: search, deezerAlbum, musicbrainzRelease, shazamTrack |
| `window.api.files.*` | методы | `client.js:164-176` | Файлы: list, delete, deleteBatch, rename, reorganize, redownload, search, streamTrackUrl, trackMetadata, trackCoverUrl, libraryTracks |
| `window.api.audit.*` | методы | `client.js:179-215` | Аудит: summary, refresh, search, invalidPaths, fixPath, reorganize, duplicates, missingLyrics, missingCovers, nonEnGenres, incompleteAlbums, tagIssues, fixTagIssue, applyCatalog, и др. |
| `window.api.radar.*` | методы | `client.js:218-228` | Радар: feed, unreadCount, artists, customLinks, discography, scan, scanProgress, cancelScan, setReleaseStatus |
| `window.api.lyrics.*` | методы | `client.js:231-235` | Тексты: search, save, get |
| `window.createQueueManager()` | функция | `queue_manager.js:6` | Фабрика компонента очереди |
| `window.DownloaderPolling` | объект | `polling.js:4` | Опрос задач и открытие редактора |
| `window.DownloaderPreflight` | объект | `preflight.js:226` | Доступ к preflight store |
| `window.DownloaderBatch` | объект | `batch.js` | Пакетные URL |
| `window.DownloaderTorrent` | объект | `torrent.js` | Загрузка torrent |
| `window.DownloaderDiscography` | объект | `discography.js` | Дискография |
| `window.DownloaderVersions` | объект | `versions.js` | Переключение версий |
| `window.TagLoader` | объект | `tag_editor/loader.js` | Загрузка состояния редактора |
| `window.TagSaver` | объект | `tag_editor/saver.js` | Сохранение тегов |
| `window.PuddletagSources` | объект | `puddletag/sources.js` | Источники тегов, MusicBrainz OAuth |
| `window.AppClipboard` | объект | `web/static/js/utils/clipboard.js` | Доступ к буферу обмена |
| `window.AppFormatters` | объект | `web/static/js/utils/formatters.js` | Форматирование |
| `downloaderComponent()` | функция | `downloader.js:6` | Компонент загрузчика |
| `fileManagerComponent()` / `tagEditorComponent()` | функция | `puddletag_workstation.js:355/359` | Алиасы рабочей станции |
| `libraryAuditComponent()` | функция | `audit/library_audit.js:17` | Компонент аудита |
| `headerSearchComponent()` | функция | `header_search.js:6` | Глобальный поиск |
| `loginModalComponent()` | функция | `login_modal.js:4` | Модалка входа |
| `lyricsModalComponent()` | функция | `lyrics_modal.js:7` | Модалка текстов |

## 5. Зависимости между модулями

- `app_store.js` инициализирует `queue` (QueueManager) и вызывает `checkAuth()`.
- `queue_manager.js` зависит от `Alpine.store('app')` для тостов и `window.QueueEditorBridge` для открытия редактора.
- `queue_editor_bridge.js` зависит от `window.DownloaderPolling` и `app.tagEditorData`.
- `puddletag_workstation.js` подмешивает 6 миксинов: `workstationNavigation`, `workstationGrid`, `workstationCovers`, `workstationActions`, `workstationSave`, `workstationCatalog`, `workstationFiles`.
- `libraryAuditComponent()` подмешивает 5 миксинов: `AuditLyrics`, `AuditCovers`, `AuditCatalogMatcher`, `AuditFixes`, `AuditTagAudit`.
- `censorship.js` динамически добавляет `Alpine.store('app').censorship`.
- `downloaderComponent()` подмешивает `DownloaderTorrent`, `DownloaderDiscography`, `DownloaderVersions`.
- Все компоненты используют `window.api.raw()` или типизированные методы `window.api.*`.
- `player.js` используется `player_tab.html` и `downloader_queue.html`/`downloader_active.html` для воспроизведения.

## 6. Мобильные особенности состояния

- Нижняя навигация (`md:hidden`) переключает `activeTab` через `@click`.
- `isDesktopLayout` отслеживает `matchMedia('(min-width: 768px)')` и управляет отступами через ResizeObserver (`--mm-mini-player-height`, `--mm-queue-pill-height`).
- `showMobileTagInspector` и `mobileTrackMenuIndex` в workstation для мобильного инспектора.
- `isMobileSearchOpen` в `app` для мобильного поиска.

## 7. Отсутствующее в текущем фронтенде (не существует)

- Нет экрана настроек (конфигурация через `.env` только).
- Нет экрана входа как отдельной страницы (только модалка `login`).
- Нет React/Vite/TypeScript — всё Vanilla JS + Alpine CDN.
- Нет SSE/WebSocket — только опрос (polling).
- Нет localStorage для auth (только сессия cookie).
- Нет indexedDB, sessionStorage.

## 8. Целевой polling по существующим механизмам

Текущие интервалы сверены с `web/static/js/store/queue_manager.js`, `downloader/polling.js`, `radar/radar.js`, `audit/censorship.js`, `audit/covers_batch.js`, `audit/lyrics_batch.js`. Query key включает все влияющие параметры. Один владелец назначает интервал; другие компоненты читают тот же query без собственного таймера. После мутации инвалидируются связанные ключи, а не запускается второй постоянный опрос.

| Процесс / query key | Владелец и запуск | Интервал | Терминал / остановка | Reload и инвалидация |
|---|---|---|---|---|
| Очередь `['queue','summary']`, `['queue','jobs']` | Оболочка приложения после auth; один владелец | 2 с при активных, 10 с иначе | При logout/401 подписка отключается; при скрытой вкладке пауза, обновление при возврате | При mount перечитать сервер; pause/resume/retry/delete/clear инвалидируют оба ключа |
| Задача `['downloads',jobId]` | Экран/панель конкретной задачи, если ID известен | 1 с | `READY`, `PARTIAL_READY`, `ERROR`, `CANCELLED`; остановить при уходе со страницы без другого наблюдателя | ID в URL/очереди; reload читает статус; создание/отмена/импорт инвалидируют задачу и очередь |
| Радар `['radar','progress']` | Видимый экран радара после старта или восстановления скана | 1,2 с | `is_running=false`, уход с экрана и logout | При открытии проверить состояние сервера; scan/cancel инвалидируют прогресс, feed и artists |
| Цензура `['audit','censorship',runId,filter]` | Видимый экран аудита при активном запуске | 3 с | Завершение запуска, скрытие экрана, logout | Reload читает список запусков и выбранный `runId`; start/action/decision/relink инвалидируют запуск, items и сводку |
| Обложки `['audit','covers','progress']` | Экран аудита при активном backfill | 1,2 с | `is_running=false`, уход с экрана, logout | При входе проверить progress; start/cancel инвалидируют progress, missing-covers, summary и библиотеку |
| Тексты `['audit','lyrics','progress']` | Экран аудита при активном сборе | 1 с | `is_running=false`, уход с экрана, logout | При входе проверить progress; start инвалидирует progress, missing-lyrics и summary |

Общее поведение: offline не превращается в «нет авторизации»; запросы приостанавливаются и возобновляются после сети с повторной проверкой состояния сервера. `401` защищённого маршрута прекращает polling и запускает проверку сессии (`/api/auth/me` может вернуть `200 authenticated:false`). `AbortError` при смене маршрута не показывает ошибку. Не держать `refetchIntervalInBackground` без сценарного основания. При нескольких клиентах сервер остаётся источником истины; нагрузку проверить на двух одновременных сессиях и длинной задаче, не умножая интервалы на число компонентов.
