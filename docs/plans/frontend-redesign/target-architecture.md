# Целевая архитектура frontend — Task #3

Статус: утверждён (как план, не как реализация). Источник: AGENTS.md §3, decisions.md, прототип v0.19.

## 1. Общие принципы

- **Web First.** Один кодовый базовый frontend для браузера, ПК и телефона.
- **Бэкенд без изменений.** Существующий Go (Chi) + SQLite + файловая архитектура + API-контракты остаются без изменений в области Task #3.
- **Сервер — источник истины.** Файловая система `MUSIC_DIR` и ID3-теги — первичные. SQLite WAL — индекс, кэш, очередь.
- **Параллельное существование.** Новый frontend существует рядом со старым (Alpine.js + Go шаблоны) до завершения миграции.
- **Никаких enterprise-слоёв.** Без микрофронтендов, без абстракций «просто ради шаблона».

## 2. Технологический стек (утверждён)

| Компонент | Решение | Назначение |
|---|---|---|
| Фреймворк | React + TypeScript (strict mode) | UI-компоненты, логика приложения |
| Сборщик | Vite | Сборка статических ресурсов, dev-сервер |
| CSS | Tailwind CSS | Оформление, дизайн-система Soft Black |
| Пакетный менеджер | pnpm + lockfile | Управление зависимостями frontend |
| UI primitives | Radix UI Primitives | Доступные примитивы (Dialog, DropdownMenu, Tabs и др.) |
| Анимации | Motion | Сложные переходы; простые — CSS transitions |
| Серверное состояние | TanStack Query | Загрузки, медиатека, метаданные, аудит, радар, поиск, мутации, кеширование, инвалидация, polling |
| Локальное UI-состояние | Zustand | Разделяемое UI-состояние, настройки оболочки и предпочтения; маршрут принадлежит React Router |
| Таблицы | TanStack Table | Редактор тегов (основной кандидат), списки |
| Виртуализация | TanStack Virtual | Большие списки и треклисты |
| Маршрутизация | React Router | Разделы, папки, категории аудита, релизы, артисты |
| Иконки | Lucide | Набор иконок |
| Тесты | Vitest | Модульные тесты |
| E2E-тесты | Playwright | Браузерные тесты, адаптивность, доступность |
| Платформенная оболочка | Tauri 2 | Desktop, Android, iOS (после завершения Web frontend) |

Запрещено: SSR, Next.js, Electron, Redux, Material UI, Bootstrap, Ant Design без отдельного обоснования.

## 3. Zero-Node.js Runtime (новое формулирование)

**Zero-Node.js Runtime** — production-приложение не требует установленного Node.js и не использует Node.js как backend-сервер.

Node.js разрешается только для:
- локальной разработки frontend;
- установки frontend-зависимостей;
- проверки типов;
- статического анализа;
- автоматического тестирования;
- сборки статических ресурсов;
- CI build stage.

Production deployment не должен требовать:
- Node.js;
- pnpm/npm;
- node_modules;
- отдельного frontend-сервера.

**Целевой production-артефакт** — `bin/music-manager`: Go-бинарник со встроенными legacy-ресурсами и проверенным результатом Vite build из `web/dist/`.

## 4. Техническая реализация встраивания и primary routing

Существующий `web/embed.go` встраивает Legacy `templates` и `static`; production build с явным tag также встраивает Vite output из `web/dist/`. Каталог `web/dist/` не коммитится.

### Промежуточная схема Task #5

- Исходники и lockfile находятся в `frontend/`; Vite использовал `base: '/app/'`, React Router — `basename="/app"`.
- Legacy обслуживал `GET /` и `/static/*`; React был доступен на `/app/*`.
- Production Go build с tag `production` включал Vite assets; обычный `go test ./...` мог выполняться без `dist` и Node.js.

### Целевая схема после Task #14 (KEX-16)

- Production по умолчанию отдаёт React на `GET /`; Vite использует `base: '/'`, React Router — `basename: '/'`.
- `/assets/*` обслуживает только существующие Vite-файлы. HTML index имеет `Cache-Control: no-cache`, хешированные assets — `public, max-age=31536000, immutable`.
- React Router сохраняет поддержку прежнего basename `/app`; `/app/*` остаётся compatibility alias, а его старые ссылки продолжают работать.
- Legacy остаётся доступен по `/legacy/` и `/legacy/*`; `/static/*` остаётся его отдельным пространством ресурсов.
- `FRONTEND_PRIMARY=legacy` переключает `GET /` на Legacy без пересборки бинарника; React остаётся доступен по `/app/*`, если assets встроены.
- Root query `/?tagEditorJob=<id|all>` остаётся Legacy handoff для старого tag editor; `/?code=...` сохраняет MusicBrainz callback. Эти два query-маршрута — явные исключения из React root.
- SPA fallback действует только для пользовательских GET/HEAD путей. Backend prefixes (`/api`, `/downloads`, `/files`, `/tags`, `/lyrics`, `/auth`, `/login`, `/logout`) не получают React index.
- `GET /downloads` имеет два существующих назначения: browser navigation с `Accept: text/html` получает React page, fetch/API с `Accept: application/json` или `*/*` сохраняет JSON endpoint Go. Backend API contract не меняется.
- Production build остаётся последовательным: pnpm install → typecheck/lint/Vitest → Playwright → Vite build → проверка index/manifest/assets → production Go build → запуск бинарника. Smoke проверяет primary root, deep links, reload, assets/404, API/health, Legacy и runtime rollback.

Обычная Go-сборка без embedded `dist` продолжает обслуживать Legacy; это сохраняет работу локальных Go-тестов и не требует Node.js. Production-binary с Vite assets по умолчанию использует React. Удаление Legacy не входит в KEX-16 и остаётся отдельной задачей KEX-38.

## 5. Платформенная архитектура

Один frontend-код для всех целей:
- Браузер (первичный);
- PWA (если оправдано);
- Tauri Desktop;
- Tauri Android;
- Tauri iOS.

Платформенные различия изолируются только там, где реально необходимы:
- адрес сервера (Web: тот же origin; Tauri: настраиваемый HTTPS URL);
- авторизация (Web: same-origin cookie; Tauri: отдельное решение после эксперимента, без ослабления `SameSite=Strict` и без bearer-токена в localStorage);
- HTTPS, CORS, cookies;
- WebView, системная кнопка назад, safe-area, системная клавиатура;
- минимальные разрешения.

Платформенные оболочки реализуются после завершения основного Web frontend. Не утверждать поддержку платформ до проверки сборок и сценариев.

До #15 выполнить ограниченный эксперимент на тестовом HTTPS Go-сервере и пустой Tauri-оболочке: зафиксировать WebView origin на Desktop/Android/iOS, вход и запрос с `SameSite=Strict`, поведение `Set-Cookie`, CORS/preflight, выход, restart и безопасное хранение сессии, системную кнопку назад, safe-area и экранную клавиатуру. Если обычный Web Fetch не проходит, сравнить платформенный HTTP transport с минимальным адаптером; выбрать механизм сессии после проверки угроз и не хранить bearer-токен в localStorage. Результат эксперимента определяет адаптер `shared/platform`, не меняя UI и типизированные операции `shared/api`.

## 6. API-клиент (единый типизированный клиент)

- `shared/api` содержит типизированные операции и нормализацию ответов. Тонкий transport получает base URL, отправляет запрос и возвращает `Response`; конфигурация URL и механизм авторизации передаются отдельно. Web использует обычный Fetch с same-origin cookie. UI не знает о transport и не вызывает Fetch напрямую. Платформенный transport вводится только при доказанной необходимости.
- Существующая авторизация: cookie HMAC-SHA256 (httpOnly, SameSite=Strict), отправка кук при same-origin запросах.
- Текущий backend опирается на `SameSite=Strict`; отдельный CSRF-токен клиенту не выдаётся. Клиент не выдумывает CSRF-заголовок. При изменении origin/схемы авторизации защита пересматривается вместе с серверным контрактом.
- `GET /api/auth/me`: `200` + `authenticated:true` означает сессию; `200` + `authenticated:false` означает отсутствующую или недействительную сессию. Защищённые маршруты могут вернуть `401 text/plain`. Клиент различает это состояние, ошибку сети, 5xx, `AbortError` и ошибку декодирования; переход ко входу выполняется только для подтверждённой потери авторизации.
- Отмена устаревших запросов (AbortController).
- Нормализация ошибок: JSON `ErrorResponse` + `text/plain` `http.Error` (известные расхождения backend, docs/api/divergences.md).
- По `Content-Type` и типу операции клиент обрабатывает JSON, `text/plain`, пустое тело/204, бинарные файлы и потоковые ответы; не читает поток как JSON. Ошибка декодирования не маскируется как 401.
- Сетевые ошибки и HTTP-статусы.
- Типизированные результаты (TypeScript интерфейсы).
- Файловые и потоковые ответы (аудио стриминг, обложки).
- Поддержка существующих фоновых операций (опрос, импорт, аудит).

Генерация типов: openapi-typescript из проверенной OpenAPI с учётом известных расхождений бэкенда. Проверить nullable/optional поля, статусы и media types; статический тип не является runtime-валидацией. Контрактные тесты клиента покрывают все перечисленные формы ответа и ошибки.

Runtime-валидация: Zod там, где оправдано (внешние данные, ответы бэкенда с известными расхождениями). Не вводить обязательное дублирование каждой TypeScript-модели схемой Zod без необходимости.

## 7. Полинг и фоновые задачи

Поллинг сохраняется на первом этапе. SSE/WebSocket не добавляются без подтверждённой необходимости.

Операции с опросом: очередь загрузок, статус задачи, прогресс радара, цензура, бэкфилл обложек и текстов. Фоновые задачи выполняются на сервере.

## 8. Границы ответственности

Нет изменений Go backend, API-контрактов, базы данных, CI/CD на этом этапе. Все изменения — только документация.

Разрешены изменения: `docs/plans/frontend-redesign/`, `docs/architecture/frontend.md`, `docs/requirements/constraints.md`, `AGENTS.md`, `docs/development/docs-map.json`.

Запрещено: реализация React frontend, установка Node.js-зависимостей, изменение Go кода, удаление старого frontend, изменение CI/CD.
