# Веб-интерфейс

## Legacy (текущий)

Сервер встраивает HTML-шаблоны и статику в Go-бинарник через `web/embed.go` (`//go:embed templates static`). Шаблоны разделены на компоненты и модальные окна. Alpine.js управляет состоянием и пользовательскими действиями, Tailwind CSS загружается через CDN. Прогресс задач обновляется асинхронным опросом API.

На ширине менее 768 CSS px содержимое вкладок прокручивается между шапкой и нижним блоком с очередью, мини-плеером и навигацией. При нехватке места очередь сжимается, сохраняя видимость плеера, навигации и части содержимого вкладки. На невысоком экране раскрытая очередь прокручивается целиком, а в альбомной ориентации её переключатель находится сбоку. Безопасные зоны устройства учитываются через CSS. На десктопе плеер и очередь плавают, а отступ под содержимым учитывает высоту мини-плеера и кнопки очереди.

Источники: [точка входа](../../web/templates/index.html), [JavaScript](../../web/static/js/), [встраивание](../../web/embed.go).

## Целевая (React + TypeScript + Vite)

Утверждённый стек: React, TypeScript (strict mode), Vite, pnpm, Tailwind CSS, Radix UI Primitives, Motion, React Router, TanStack Query, Zustand, TanStack Table, TanStack Virtual, Lucide, Vitest, Playwright. Платформенная оболочка: Tauri 2.

Один кодовый базовый frontend для браузера, ПК и телефона. Production-артефакт — Go-бинарник со встроенным собранным frontend через `go:embed`. Node.js требуется только для разработки, тестирования и сборки (Zero-Node.js Runtime, см. `docs/requirements/constraints.md` SYS-03).

Детальная спецификация: `docs/plans/frontend-redesign/target-architecture.md`, `docs/plans/frontend-redesign/frontend-structure.md`, `docs/plans/frontend-redesign/design-system.md`, `docs/plans/frontend-redesign/migration-plan.md`.

Legacy frontend сохраняется до завершения миграции. Правила поддержки legacy не отменяются.

## Фундамент KEX-7

Исходники React и lockfile находятся в `frontend/`. Vite использует `base: '/app/'` и очищает `web/dist/` перед сборкой; React Router использует `basename="/app"`. Пока доступна только stub-страница и вложенный демонстрационный маршрут. Функциональные разделы остаются в legacy на `/`.

Обычная Go-сборка встраивает только `web/templates` и `web/static` и не требует `web/dist/`. Build tag `production` включает `web/app_assets_production.go` с `go:embed all:dist`. `scripts/build-production.sh` устанавливает зависимости по lockfile, выполняет typecheck, lint и Vitest, собирает Vite, проверяет manifest и ссылки из HTML, затем создаёт статический Go-бинарник. CI использует тот же скрипт; `scripts/deploy.sh` получает проверенный бинарник либо запускает этот скрипт до установки.

Роутер отдаёт `/app/` и вложенные URL через SPA fallback, а `/app/assets/*` только из реально встроенных файлов. HTML имеет `Cache-Control: no-cache`, хешированные assets — `public, max-age=31536000, immutable`. Путь `/`, legacy статика и API не меняются. Отсутствие `dist` либо ссылочного ресурса блокирует production-сборку или проверку; откат выпуска выполняется штатным deploy-скриптом к прежнему бинарнику.

## Оболочка KEX-8

React Router задаёт разделы по URL: `/app/downloads`, `/app/soundcloud`, `/app/library`, `/app/radar`, `/app/audit`. Общий список разделов формирует Sidebar от 768 CSS px и нижнюю навигацию на более узких экранах. Медиатека хранит текущую физическую папку в `?path=`: поиск папок идёт через `/files/directories`, треки открытой папки через `/files`, а теги через `/tags`. Черновики привязаны к буквальному пути MP3; запись идёт через `/tags/batch-edit` с результатом по каждой дорожке. Внешние тексты сохраняются через `/lyrics`. Пока другие страницы не перенесены, каждый маршрут явно сообщает о будущем функционале и даёт рабочую ссылку на legacy `/`.

Токены Soft Black живут в `frontend/src/styles.css`, общие компоненты — в `frontend/src/shared/ui/`, оболочка — в `frontend/src/app/`. Шапка читает `GET /api/auth/me` через `shared/api` и TanStack Query. Она различает подтверждённую сессию, её отсутствие и ошибку проверки. Поиска и плеера в новой оболочке нет.

## Авторизация и API KEX-9

Единый типизированный API-клиент находится в `frontend/src/shared/api/` (`transport.ts`, `errors.ts`, `client.ts`, `auth.ts`). Типы генерируются из `docs/api/openapi/openapi.yaml` через `openapi-typescript` (dev-зависимость) с runtime-валидацией полей авторизации, где OpenAPI-схема не задаёт `required` (`AuthMeResponse`, `LoginResponse`), и разбором `text/plain` JSON-ответов `http.Error` (`SEC-03`, `API-01`).

Клиент отправляет запросы с `credentials: 'same-origin'`, поддерживает `json`, `text/plain`, `204`/пустое тело, бинарные (`Blob`) и потоковые (`ReadableStream`) ответы, а также отмену через `AbortSignal`/`AbortController`. Ошибки классифицируются на `unauthorized` (401), `http` (прочие 4xx), `server` (5xx), `network`, `decode` и `aborted`.

Модуль `frontend/src/features/auth/` реализует `/app/account` (форма входа, просмотр и завершение активной сессии, состояние сбоя проверки сессии). Состояние сессии синхронизируется через TanStack Query (`['auth', 'me']`). Подтверждённый `401` защищённого маршрута переводит на `/app/account` с сохранением безопасного внутреннего пути возврата (`returnTo`), тогда как `401` формы `POST /login` отображается в форме, а `5xx`/сеть/декодирование/отмена никогда не считаются выходом.

## Загрузчик KEX-10

Модуль `frontend/src/features/downloader/` заменяет заглушку `/app/downloads` на рабочий интерфейс загрузчика поверх типизированных операций `frontend/src/shared/api/downloads.ts` и TanStack Query (`['queue', 'summary']`, `['queue', 'jobs']`, `['downloads', id]`, `['downloads', id, 'tracks']`), где выбранная задача хранится в URL (`?job=<id>`). Поддерживаются одиночные и пакетные ссылки (включая URL SoundCloud), дискографии артистов, pre-flight выбор дорожек, управление очередью (пауза, возобновление, повтор, отмена, очистка) и выбор источника трека/релиза с политикой версии и предпрослушиванием фрагментов.

## SoundCloud KEX-11

Маршрут `/app/soundcloud` показывает результаты треков, альбомов и плейлистов через типизированный `shared/api/soundcloud.ts`. Каждая группа имеет собственный cursor; TanStack Query сохраняет догруженные страницы в памяти текущей вкладки. Запрос и выбранный тип представлены в URL, поэтому после перезагрузки выполняется новый поиск. `/app/soundcloud/details?url=…` получает сведения и треклист через существующий Pre-Flight и доступен по прямой ссылке.

Одиночная и пакетная постановка SoundCloud URL проходит через общую очередь. В `internal/features/downloader/queue.go` проверка permalink и запись задачи защищены одной блокировкой; повтор возвращает прежний ID при любом статусе до удаления задачи. Для остальных источников постановка не меняется.

Прямой импорт готовой задачи выполняется строго последовательно: `GET /downloads/{id}/tracks` → `POST /tags/batch` (`reorganize: true`) с проверкой полного переноса (`requireCompleteBatch`) → `DELETE /downloads/{id}?imported=true`; при сбое импорта временные файлы и задача сохраняются. Переход в legacy-редактор тегов использует параметр `/?tagEditorJob=<id|all>` (обрабатывается в `web/static/js/store/app_store.js`). Безопасная повторная загрузка (`POST /files/redownload`) и подтверждение замены дорожек (`POST /files/redownload/{jobID}/confirm`) требуют явного подтверждения пользователя и сохраняют исходные файлы до завершения замены.

## Аудит KEX-13

Маршруты `/app/audit` и `/app/audit/:category` используют типизированный `frontend/src/shared/api/audit.ts`. Сводка и категории хранят серверные ответы в TanStack Query; действия инвалидируют audit-запросы. Дубликаты удаляются только через `POST /api/audit/duplicates/resolve` с явным `keep_path`, а неполный альбом передаёт на дозагрузку подтверждённые каталожные позиции диска и трека. Фоновые задачи текстов/обложек опрашиваются во время работы и обновляют список по завершении. Цензурные свидетельства и решения сохраняются отдельно от MP3/LRC; браузер воспроизводит фрагменты через защищённый аудио-endpoint. Legacy аудит остаётся доступен на `/` до общей приёмки миграции.

До завершения миграции baseline CI отдельно проверяет действующий legacy-аудит на реальном изолированном сервере; этот тест не заменяет React Playwright.
