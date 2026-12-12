# Сравнение сценариев со старым фронтендом и прототипом v0.19

Источник прототипа: `../../design/prototype.html` (версия v0.19, демо-режим). Источник старого фронтенда: `web/templates/`, `web/static/js/`. Оценка представления: `fully` — полностью, `partially` — частично, `absent` — отсутствует, `differently` — иначе, `needs approval` — требует согласования. Решение об удалении функций не принимается (отсутствие нового требования ≠ разрешение на удаление).

Для каждого сценария прототипа указан конкретный endpoint старого бэкенда или объяснение, почему endpoint не требуется.

## Навигация

| Элемент | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Вкладка Загрузки | `activeTab='downloader'`, ящик очереди | `nav downloads`, демо-задачи | `fully` | Прототип только демо-данные, без API. Endpoint: `POST/GET /downloads` |
| Вкладка SoundCloud | `downloader/soundcloud_search.js`, модалка поиска | `nav soundcloud`, демо-каталог | `fully` | Демонстрационные данные, без поиска API. Endpoint: `GET /api/downloads/soundcloud/search` |
| Вкладка Медиатека | `activeTab='files'`, Puddletag workstation | `nav tags`, папки + инспектор тегов | `fully` | Демонстрационное редактирование тегов (contenteditable). Endpoint: `GET /files?path=` |
| Вкладка Аудит | `activeTab='audit'`, 8 подкатегорий | `nav audit`, 6 категорий проблем | `fully` | Прототип: только сводка и исправление, без фоновых опросов. Endpoint: `GET /files/audit/summary` |
| Вкладка Радар | `activeTab='radar'`, лента + артисты | `nav radar`, лента + артисты | `fully` | Демонстрационные данные, без реального сканирования. Endpoint: `GET /api/radar/feed`, `GET /api/radar/artists` |
| Вкладка Плеер | `activeTab='player'`, полноценный плеер | **Отсутствует** | `absent` | Плеер не в прототипе. Endpoint: `GET /api/tracks/{id}/stream`, `/metadata`, `/cover` |
| Глобальный поиск (Ctrl+K) | `header_search.js`, `/files/search` | **Отсутствует** | `absent` | Поиск не в прототипе. Endpoint: `GET /files/search?query=` |
| Экран входа (auth) | Модалка `login` | **Отсутствует** | `absent` | Прототип в демо-режиме без auth. Endpoint: `POST /login`, `POST /logout`, `GET /api/auth/me` |
| Настройки | **Отсутствуют** (через `.env`) | **Отсутствует** | `absent` | Оба не имеют настроек UI. Endpoint не требуется (конфиг через env) |

## Загрузки (Downloader)

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Добавить задачу загрузки | `POST /downloads`, форма URL | `addModal()` демо, без API | `partially` | Интерфейс ähnlich, но данные демо. Endpoint: `POST /downloads` |
| Пакетная загрузка | `POST /downloads/batch`, `batch.js` | **Не представлен** | `absent` | В прототипе только одна ссылка. Endpoint: `POST /downloads/batch` |
| Pre-flight проверка | `POST /downloads/preflight`, модалка выбора треков | **Не представлен** | `absent` | Дедупликация и выбор треков отсутствуют. Endpoint: `POST /downloads/preflight` |
| Выбор источника релиза | `release_source_picker.js`, сопоставление треклистов | `sourceModal()` демо-сопоставление | `partially` | Демонстрационное, без реальных кандидатов. Endpoint: `GET /api/downloads/candidates`, `POST /api/downloads/releases/switch-source` |
| Переключение версии трека | `versions.js`, `switch-version` | **Не представлен** | `absent` | Endpoint: `POST /api/downloads/tracks/{id}/switch-version` |
| SoundCloud поиск | `GET /api/downloads/soundcloud/search` | `scPage()` демо-каталог | `partially` | Данные демо, без поиска API. Endpoint: `GET /api/downloads/soundcloud/search` |
| Торрент-загрузка | `POST /downloads/torrent` стаб `400` | **Не представлен** | `absent` | Endpoint: `POST /downloads/torrent` (стаб, бэкенд не поддерживает) |
| Опрос прогресса задачи | `GET /downloads/{id}` каждую 1 с | Демо-прогресс `p` | `differently` | Прототип: статичный прогресс, без API. Endpoint: `GET /downloads/{id}` |
| Очередь задач (список и summary) | `GET /downloads`, `GET /downloads/queue/summary` | Заголовок очереди со счётчиком | `partially` | Без статусов и деталей задач. Endpoint: `GET /downloads`, `GET /downloads/queue/summary` |
| Пауза/возобновление/повтор/отмена очереди | `POST /downloads/pause|resume|retry-failed`, `DELETE /downloads/{id}` | `pauseAll()`, `retryTask()`, `removeTask()` демо | `partially` | Без реальных API. Endpoint: `POST /downloads/pause`, `POST /downloads/resume`, `POST /downloads/{id}/retry`, `DELETE /downloads/{id}` |
| Очистка завершённых | `POST /downloads/clear-completed` | `clearDone()` демо | `partially` | Без API. Endpoint: `POST /downloads/clear-completed` |
| Принятие релиза в медиатеку | `POST /tags/batch` + `finishImport` | `Открыть медиатеку →` кнопка | `partially` | Без реального импорта. Endpoint: `POST /tags/batch`, `DELETE /downloads/{id}?imported=true` |
| Предпрослушивание аудио | `GET /api/downloads/preview` | **Не представлен** | `absent` | Endpoint: `GET /api/downloads/preview` |

## Медиатека и редактор тегов (Puddletag)

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Навигация по каталогу | `GET /files?path=`, хлебные крошки, рекурсия | `foldersPage()` папки | `fully` | Демонстрационные папки. Endpoint: `GET /files?path=` |
| Инлайн-редактирование тегов | `workstation_grid.js`, contenteditable ячейки | `contenteditable` в таблице | `fully` | Демонстрационные данные. Endpoint: `GET /tags?path=`, `POST /tags/batch` |
| Мультиселект и пакетное сохранение | `selectedIndices`, `POST /tags/batch` | `selected`, `saveTags()` демо | `fully` | Без реального API. Endpoint: `POST /tags/batch` |
| Редактирование группой полей (массовое) | Инспектор тегов, разные значения | `fields` инспектор, черновик `draft` | `fully` | Демонстрационное. Endpoint: `POST /tags/batch` |
| Поиск и фильтр треков | `searchFilter` в сетке | `trackSearch` фильтр | `fully` | — |
| Сортировка и пагинация | `sortColumn`, `pageSize=100`, пагинация | `sortTracks()` без пагинации | `partially` | Нет пагинации в прототипе. Endpoint: `GET /files?path=` |
| Обложки (поиск, загрузка, удаление) | `GET /tags/covers/search`, `GET /tags/cover` | `artModal()` демо-обложки | `partially` | Данные демо. Endpoint: `GET /tags/covers/search?query=`, `GET /tags/cover?path=` |
| Тексты (.lrc/.txt) | `lyrics_modal.js`, `/lyrics*` | `tagTab='lyrics'` демо | `partially` | Без реальных файлов. Endpoint: `GET/POST/DELETE /lyrics*` |
| Сверка с Deezer/MusicBrainz/Shazam | `GET /api/catalog/search`, `recognize-audio` | `metadata()` демо-сверка | `partially` | Без API. Endpoint: `GET /api/catalog/search`, `POST /tags/recognize-audio` |
| Пакетные преобразования (case, auto-number, search/replace) | `workstation_actions.js` | **Не представлен** | `absent` | Локальные преобразования → `POST /tags/batch` при сохранении; переименование файлов → `POST /files/rename-pattern` |
| Редактор тегов в модальном окне | `tagEditorComponent()` в модалке | Инспектор тегов в сайдбаре | `differently` | Разная компоновка. Endpoint: `GET /tags?path=`, `POST /tags/batch` |
| Горячие клавиши (Ctrl+S, Delete) | `puddletag_workstation.js` `keydown` | `Ctrl+Z`, `Ctrl+S` в демо | `differently` | — |

## Аудит медиатеки

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Сводка аудита (8 метрик) | `GET /files/audit/summary` | `audit-summary` 2 метрики | `partially` | Меньше метрик в прототипе. Endpoint: `GET /files/audit/summary` |
| Пропущенные тексты | `GET /files/audit/missing-lyrics`, фоновый сбор | Категория `lyrics` | `partially` | Без фонового опроса прогресса. Endpoint: `GET /files/audit/missing-lyrics`, `POST /files/audit/missing-lyrics/fetch-all` |
| Пропущенные обложки | `GET /files/audit/missing-covers`, бэкфилл | Категория `covers` | `partially` | Без фонового опроса. Endpoint: `GET /files/audit/missing-covers`, `POST /files/audit/missing-covers/backfill-all` |
| Дубликаты | `GET /files/audit/duplicates`, исправление/удаление | Категория `duplicates` | `partially` | Без безопасной проверки. Endpoint: `GET /files/audit/duplicates`, `POST /files/audit/duplicates/fix-all` |
| Некорректные пути | `GET /files/audit/invalid-paths`, исправление | Категория `paths` | `partially` | Без списка причин. Endpoint: `GET /files/audit/invalid-paths`, `POST /files/audit/fix-path` |
| Неанглийские жанры | `GET /files/audit/non-en-genres`, перезапись | Категория `genres` | `partially` | Endpoint: `GET /files/audit/non-en-genres`, `POST /files/audit/retag-genres` |
| Проблемы тегов | `GET /files/audit/tag-issues`, исправление | Категория `tags` | `partially` | Без детальных дефектов. Endpoint: `GET /files/audit/tag-issues`, `POST /files/audit/tag-issues/fix-*` |
| Конфликты исполнителей | `GET /files/audit/artist-conflicts` | **Не представлен** | `absent` | Endpoint: `GET /files/audit/artist-conflicts`, `POST /files/audit/artist-conflicts/resolve` |
| Дозагрузка релиза (AUD-03) | `GET/POST /files/audit/incomplete-albums*` | Категория `releases` | `partially` | Демонстрационное. Endpoint: `GET /files/audit/incomplete-albums`, `POST /files/audit/incomplete-albums/download-missing` |
| Аудит цензуры (AUD-04) | `GET/POST /api/audit/censorship*`, решение, аудио-спот | **Не представлен** | `absent` | Endpoint: `GET/POST /api/audit/censorship`, `POST /api/audit/censorship-items/{itemID}/decision`, `GET /api/audit/censorship-items/{itemID}/audio` |
| Реорганизация библиотеки | `POST /files/audit/reorganize` | **Не представлен** | `absent` | Endpoint: `POST /files/audit/reorganize` |
| Нормализация Navidrome | `POST /files/audit/normalize-navidrome` | **Не представлен** | `absent` | Endpoint: `POST /files/audit/normalize-navidrome` |
| Поиск по индексу аудита | `GET /files/audit/search` | Поиск по проблемам | `partially` | Только по проблемам, не глобальный. Endpoint: `GET /files/audit/search` |
| Индикатор активного сканирования | **Отсутствует в старом фронтенде** | **Отсутствует в прототипе** | `absent` | Дефект из `external-acceptance.md`. Endpoint: `POST /files/audit/refresh`, `GET /files/audit/summary` |

## Release Radar

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Лента новинок с пагинацией | `GET /api/radar/feed` | `radar-grid` карточки релизов | `fully` | Демонстрационные данные. Endpoint: `GET /api/radar/feed` |
| Непрочитанные релизы | `unreadCount` | Счётчик `Новые релизы` | `fully` | Демонстрационное. Endpoint: `GET /api/radar/unread-count` |
| Артисты медиатеки с пробелами | `GET /api/radar/artists` | `radar-artists` таблица | `fully` | Демонстрационные данные. Endpoint: `GET /api/radar/artists` |
| Дискография артиста | `GET /api/radar/artists/{name}/discography` | `discRender()` модалка | `partially` | Данные демо, без реального каталога. Endpoint: `GET /api/radar/artists/{name}/discography` |
| Пользовательские ссылки артиста | `POST /api/radar/artists/{name}/custom-links` | `catalog-fields` инпуты | `partially` | Без сохранения API. Endpoint: `POST /api/radar/artists/{name}/custom-links` |
| Скан релиза/всех артистов | `POST /api/radar/scan`, опрос `/progress` | `radarScan()` демо | `partially` | Без реального сканирования. Endpoint: `POST /api/radar/scan`, `GET /api/radar/progress` |
| Статус релиза (ignored/downloaded) | `POST /api/radar/releases/{id}/status` | `toggleHidden()` демо | `partially` | Без API. Endpoint: `POST /api/radar/releases/{id}/status` |
| Добавление релиза в очередь из радара | `POST /downloads` из `source_url` | `radarQueue()`/`releaseQueue()` демо | `partially` | Без API. Endpoint: `POST /downloads` |

## Воспроизведение (Player)

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Воспроизведение трека | `GET /api/tracks/{id}/stream`, Range | **Отсутствует** | `absent` | Плеер не в прототипе. Endpoint: `GET /api/tracks/{id}/stream` |
| Мини-плеер | `audio_player.html` в dok | **Отсутствует** | `absent` | Endpoint: `GET /api/tracks/{id}/stream` |
| Очередь воспроизведения (Tape Rack) | `player.playlist` | **Отсутствует** | `absent` | Endpoint: `GET /api/tracks/{id}/stream` (через очередь треков) |
| Тексты в плеере (LRC/TXT) | `player.loadLyrics()` | **Отсутствует** | `absent` | Endpoint: `GET /lyrics?path=` |
| Спектр и технические характеристики | `player.startVisualizer()` | **Отсутствует** | `absent` | Endpoint: `GET /api/tracks/{id}/metadata` |
| Горячие клавиши (Space, arrows, M, L) | `player.js` `keydown` | **Отсутствует** | `absent` | Endpoint не требуется (обработка нажатий на фронтенде) |

## Глобальный поиск

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Поиск треков/альбомов/артистов (Ctrl+K) | `GET /files/search?query=` | **Отсутствует** | `absent` | Endpoint: `GET /files/search?query=` |
| Переход к папке из результата поиска | `navigateToDir()` | **Отсутствует** | `absent` | Endpoint: `GET /files?path=` (после перехода) |

## Аутентификация

| Сценарий | Старый фронтенд | Прототип v0.19 | Оценка | Примечания / Endpoint |
|---|---|---|---|---|
| Вход (логин/пароль) | `POST /login`, модалка | **Отсутствует** | `absent` | Прототип в демо-режиме. Endpoint: `POST /login` |
| Выход | `POST /logout` | **Отсутствует** | `absent` | Endpoint: `POST /logout` |
| Проверка сессии | `GET /api/auth/me` | **Отсутствует** | `absent` | Endpoint: `GET /api/auth/me` |

## Элементы, отличающиеся по компоновке

| Элемент | Старый фронтенд | Прототип v0.19 | Оценка |
|---|---|---|---|
| Нижняя навигация | 5 кнопок (Загрузка, Медиатека, Радар, Плеер, Аудит) | Боковое меню (Загрузки, SoundCloud, Медиатека, Аудит, Радар) | `differently` |
| Редактор тегов | Модальное окно поверх вкладки | Инспектор в сайдбаре справа | `differently` |
| Плеер | Отдельная вкладка + мини-плеер | **Отсутствует** | `absent` |
| Панель действий редактора | Тулбар над таблицей | Кнопки в шапке папки | `differently` |
| Очередь загрузок | Ящик внизу (dock) | Инспектор задачи справа | `differently` |

## Сценарии legacy, отсутствующие или неполные в прототипе

Ниже 14 укрупнённых сценариев для качественного сравнения; число не является количеством строк матрицы или requirement IDs. Точный итог по 47 строкам, включая 18 со статусом `absent`, находится в `equivalence-matrix.md`. Отсутствие в прототипе не разрешает удаление функции:

1. **Плеер** (вкладка + мини-плеер + тексты + спектр + горячие клавиши) — PLAY-01/PLAY-02, `GET /api/tracks/{id}/stream`
2. **Глобальный поиск** (Ctrl+K) — LIB-09, `GET /files/search?query=`
3. **Аутентификация** (вход/выход/сессия) — SEC-03, `POST /login`, `POST /logout`, `GET /api/auth/me`
4. **Аудит цензуры** (AUD-04) — аудио-спот, решения, квоты, `GET/POST /api/audit/censorship*`
5. **Конфликты исполнителей** — разрешение неопределённости, `GET/POST /files/audit/artist-conflicts*`
6. **Реорганизация библиотеки** — массовые файловые операции, `POST /files/audit/reorganize`
7. **Нормализация Navidrome** — нормализация прав/тегов, `POST /files/audit/normalize-navidrome`
8. **Пакетные преобразования тегов** (case, auto-number, search/replace) — LIB-04, локально + `POST /tags/batch` при сохранении
9. **Pre-flight проверка и выбор треков** — DL-02, `POST /downloads/preflight`
10. **Выбор источника / переключение версии** — DL-05/DL-06, `POST /api/downloads/tracks/{id}/switch-version`
11. **Торрент (стаб)** — DL-01, SYS-02, `POST /downloads/torrent` (стаб `400`, бэкенд не поддерживает)
12. **Предпослушивание аудио** — `GET /api/downloads/preview`
13. **Повторная загрузка (redownload)** — DL-10, `POST /files/redownload*`
14. **Временные файлы и импорт** — DL-09, `DELETE /downloads/{id}?imported=true`

Примечание: список группирует разные строки матрицы, а часть перечисленного представлена в прототипе частично. Для количества и приёмки использовать стабильные `FR-*` ID матрицы. Предпрослушивание — отдельная строка `FR-DL-PREVIEW-01`; поиск папок и треков текущей папки отделён от отложенного глобального Ctrl+K.

## Функции прототипа и покрытие API

| Функция прототипа | Статус бэкенда | Примечание |
|---|---|---|
| SoundCloud поиск с реальными кандидатами | Есть API (`/api/downloads/soundcloud/search`) | но данные прототипа — демо |
| Deezer/MusicBrainz сверка тегов | Есть API (`/api/catalog/search`, Deezer) | но данные прототипа — демо |
| Редактирование тегов с сохранением | Есть API (`/tags/batch`) | но данные прототипа — демо |
| Сохранение пользовательских ссылок артиста | Есть API (`/api/radar/artists/{name}/custom-links`) | но divergence #7 (500 вместо 404) |
| Редактирование обложек | Есть API (`/tags/covers/search`, `/tags/cover`) | но данные прототипа — демо |
| Поиск физических папок по исполнителю и альбому во всей медиатеке | Нет API для поиска по всему дереву; `GET /files?path=` читает только открытый уровень | Нужен контракт `GET /files/directories` до #10; `demoFolders[]` показывает результат без запроса |

Прототип использует демонстрационные данные. Для поиска физических папок по всей медиатеке существующего API недостаточно; остальные функции этой таблицы имеют указанные API, но прототип к ним не обращается.

## Demo-кнопки и демо-данные в прототипе

- `initialTasks[]` — 6 демонстрационных задач загрузки с фиксированными статусами
- `demoFolders[]` / `folderTracks()` — демонстрационные папки и треки
- `issues[]` — демонстрационные проблемы аудита с фиксированными количествами
- `radarItems[]` / `radarArtists[]` — демонстрационные релизы и артисты
- `scCatalog[]` — демонстрационный каталог SoundCloud
- `catalogLinks[]` — демонстрационные ссылки артистов
- Кнопка "Сбросить демо" (`resetDemo()`) — сбрасывает все демо-данные
- Статус "Демо-режим" в подвале сайдбара
- Все действия (`addTask()`, `fix()`, `confirmFix()`, `saveTags()`) — только изменение демо-состояния в памяти, без API

## Упрощённые потоки в прототипе (по сравнению со старым фронтендом)

- Нет авторизации (все действия доступны без входа)
- Нет реальных API-вызовов (все данные в памяти)
- Нет фоновых опросов (прогресс статичный или имитируется `setTimeout`)
- Нет обработки ошибок API (все действия успешны)
- Нет подтверждения удаления (мгновенное удаление в демо)
- Нет пагинации в медиатеке (все треки сразу)
- Нет детальных страниц задач (только базовый статус)
- Нет соединения с файловой системой (нет загрузки/сохранения файлов)

## Навигационные изменения

| Аспект | Старый фронтенд | Прототип v0.19 |
|---|---|---|
| Расположение навигации | Верхняя (header.html) + нижняя мобильная | Боковой сайдбар слева |
| Вкладки | Загрузки, Медиатека, Аудит, Радар, Плеер | Загрузки, SoundCloud, Медиатека, Аудит, Радар |
| Плеер | Отдельная вкладка | **Отсутствует** |
| SoundCloud | Модуль внутри Загрузок | Отдельная навигационная кнопка |
| Поиск | Ctrl+K в шапке | Поиск внутри разделов (папки, задачи, проблемы) |
| Вход | Модалка `login` | **Отсутствует** (демо-режим) |

## Опасные файловые операции (требуют осторожной миграции)

| Операция | Старый фронтенд | Прототип | Endpoint | Риск |
|---|---|---|---|---|
| Удаление файла/папки | `DELETE /files?path=` с подтверждением | `deleteSelected()` без подтверждения | `DELETE /files?path=` | Потеря данных |
| Пакетное удаление | `DELETE /files` с `paths[]` | **Не представлен** | `DELETE /files` | |
| Переименование/перемещение | `POST /files/rename` | `editCell()` в демо | `POST /files/rename` | Повреждение путей |
| Реорганизация библиотеки | `POST /files/audit/reorganize` | **Не представлен** | `POST /files/audit/reorganize` | Массовое перемещение |
| Исправление путей (все) | `POST /files/audit/fix-all-paths` | **Не представлен** | `POST /files/audit/fix-all-paths` | |
| Удаление дубликатов (все) | `POST /files/audit/duplicates/fix-all` | `fix()` одна проблема | `POST /files/audit/duplicates/fix-all` | |
| Удаление цензурированного трека | `DELETE /files?path=` через `deleteCensoredTrack()` | **Не представлен** | `DELETE /files?path=` | |

## Вердикт по presenza в прототипе

- **Полностью представлено:** Навигация (без плеера/поиска), базовый просмотр медиатеки, базовый просмотр аудита, базовый радар.
- **Частично представлено:** Загрузки (без pre-flight, sources, versions), редактор тегов (без пакетных преобразований), аудит (без цензуры, конфликтов, реорганизации).
- **Отсутствует:** Плеер, глобальный поиск, аутентификация, настройки, аудит цензуры, торрент, предпрослушивание, повторная загрузка, временные файлы/импорт, нормализация Navidrome, конфликты исполнителей, пакетные преобразования тегов.

Решение об удалении отсутствующих в прототипе функций не принято. MVP и отложенные сценарии указаны в матрице; судьба плеера и Ctrl+K требует отдельного решения перед полной миграцией.

> **Наличие endpoint ≠ поддержка сценария:** наличие HTTP-эндпоинта в роутере или OpenAPI не является доказательством поддержки всего пользовательского сценария. Известные расхождения (docs/api/divergences.md) показывают, что endpoint может возвращать нестандартные коды (400 вместо 404, 500 вместо 404), не-JSON тела ошибок (text/plain вместо application/json) или быть стабом (торрент). При планировании миграции каждого сценария проверяются контракт, коды ответов, форма тела и реальная возможность бэкенда, а не только наличие маршрута.
