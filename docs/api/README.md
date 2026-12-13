# HTTP API

[OpenAPI 3.0.3](openapi/openapi.yaml) описывает HTTP-контракты Music Service. Актуализация сверена с исходниками main на [коммите 4c9c7529be16](https://github.com/kex1tu/music_service/commit/4c9c7529be16e6e1166034d4c266aed530abf6af): регистрация Chi, feature modules, обработчики авторизации, загрузок, файлов, тегов и публичного каталога MusicBrainz.

## Сессия и права

Защищённые маршруты принимают cookie сессии, Authorization: Bearer и совместимый query-параметр token. Предпочтительны cookie и заголовок; токен в URL может попасть в журналы. Проверка токена и загрузка текущего пользователя выполняются backend. /api/auth/me доступен без сессии и возвращает authenticated=false, если пользователь не установлен; для проверки сессии он использует cookie или Bearer.

x-required-role: admin — расширение OpenAPI для операций с RequireRole("admin"). Условные проверки полномочий описываются отдельно в ответах: например, radar_release_id при создании задания требует admin, а user должен указывать собственное job_id при смене источника. 401 означает отсутствие действующей сессии, 403 — недостаточные полномочия или другое ограничение операции, 404 используется также для чужих заданий и staging. Ошибки middleware в текущей реализации имеют Content-Type text/plain; ошибки httputil.RespondError — application/json. Не следует считать все ошибки JSON.

## Структура и проверки

- openapi.yaml — входная спецификация и таблица путей.
- paths/ — общие Path Item для действующих маршрутов и их алиасов.
- schemas/ — схемы данных.
- [HTTP-архитектура](../architecture/http-api.md) — устройство интеграции с React.
- [Разбор расхождений API](divergences.md) — исторические наблюдения и открытые задачи, не описание текущего контракта.

TestOpenAPIRoutes валидирует OpenAPI и сравнивает набор HTTP-методов и путей с Chi при включённых production-модулях. Frontend-маршруты /, /app/* и /music-assets/* исключены; x-chi-path задаёт wildcard Chi. Этот тест не доказывает соответствие каждого тела ответа и каждой ветви бизнес-логики. API-types проверяет точное совпадение generated TypeScript со спецификацией.

```bash
go test -v ./internal/doccheck ./internal/api -run 'TestDocumentation|TestOpenAPI'
pnpm --dir frontend generate:api
git diff --exit-code -- frontend/src/shared/api/generated/openapi.ts
pnpm --dir frontend typecheck
git diff --check
```

Контракт сохраняет все действующие HTTP-алиасы, включая пути с историческими названиями. Удаление маршрутов или изменение бизнес-логики не входит в актуализацию документации.
