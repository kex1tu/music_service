# React frontend

React 19 + TypeScript strict + Vite — production SPA. Исходники и pnpm lockfile находятся в frontend/. Go обслуживает собранный интерфейс с того же origin, что и HTTP API. Node.js требуется для разработки, проверок и сборки, не для production runtime.

## Структура

| Каталог | Назначение |
| --- | --- |
| [app](../../frontend/src/app/) | Shell, навигация, маршруты и индикатор аккаунта |
| [features/auth](../../frontend/src/features/auth/) | Сессия, регистрация и вход |
| [features/downloader](../../frontend/src/features/downloader/) | Загрузки и очередь |
| [features/library](../../frontend/src/features/library/) | Медиатека, staging и backfill editors |
| [features/audit](../../frontend/src/features/audit/) | Проверки и фоновые операции |
| [features/radar](../../frontend/src/features/radar/) | Лента и карточка релиза |
| [features/soundcloud](../../frontend/src/features/soundcloud/) | Поиск и детали SoundCloud |
| [shared/api](../../frontend/src/shared/api/) | Типизированные HTTP-вызовы и ошибки |
| [shared/ui](../../frontend/src/shared/ui/) | Общие UI-компоненты и подтверждения |

## Навигация

| URL | Экран |
| --- | --- |
| / | Перенаправление на /downloads внутри React |
| /downloads | Загрузки |
| /soundcloud, /soundcloud/details | Поиск и детали SoundCloud |
| /library | Медиатека |
| /library/staging | Редактор загрузок |
| /library/backfill | Редактор дозагрузки |
| /radar, /radar/releases/:id | Радар и релиз |
| /audit/:category? | Аудит |
| /account | Аккаунт |

Фирменные SVG Signal M хранятся в `frontend/src/assets/branding/`: горизонтальный логотип используется в раскрытом sidebar и README, символ — в свёрнутом sidebar, мобильной шапке и favicon. Vite обрабатывает их как ресурсы приложения; отдельный runtime-каталог или новый HTTP-маршрут не требуется.

React Router поддерживает прямые ссылки и историю браузера; /app/* — действующий совместимый basename. /components и /grid-lab подключаются только в DEV. Shell использует боковую и нижнюю навигацию и проверяет сессию перед отображением защищённых разделов.

## Состояние и взаимодействие

- TanStack Query хранит серверное состояние, включая общий session query. После успешных auth-операций обновляется auth cache, выход и 401 очищают пользовательские query caches.
- URL хранит состояние навигации и параметры отдельных страниц (например, q/page/sort/path медиатеки).
- React hooks хранят локальное состояние; свернутая боковая панель сохраняется в localStorage. БД и сервер, а не localStorage, определяют полномочия пользователя.
- Tailwind CSS, Radix UI, Lucide, TanStack Table и Virtual входят в фактические зависимости. ConfirmProvider предоставляет интерфейс подтверждения действий. Подробный стек проверяется по package.json.
- UI скрывает административные операции для user; безопасность обеспечивается также backend. См. [аккаунты](accounts.md).

## Сборка и HTTP

Vite base=/, outDir=web/dist, assetsDir=music-assets, manifest=true. Production-сборка встраивает dist через go:embed и build tag production. Обычная Go-сборка без тега не обслуживает production SPA. HTML получает Cache-Control: no-cache, хешированные ресурсы /music-assets/* — immutable. Отсутствующий asset возвращает 404, а не HTML shell; /assets/ не используется приложением.

GET /downloads обслуживает HTML navigation либо JSON API в зависимости от Accept. SPA fallback не заменяет API и другие зарезервированные маршруты. Параметр /?tagEditorJob= передаёт пользователя в staging editor. Предпрослушивание использует защищённые HTTP-аудиомаршруты.

Источники: [package.json](../../frontend/package.json), [main.tsx](../../frontend/src/main.tsx), [App.tsx](../../frontend/src/app/App.tsx), [vite.config.ts](../../frontend/vite.config.ts), [router.go](../../internal/api/router.go), [HTTP-взаимодействие](http-api.md).
