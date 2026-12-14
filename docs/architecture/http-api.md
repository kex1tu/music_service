# Взаимодействие frontend и backend

Браузер обращается к Go через HTTP на том же origin. [OpenAPI](../api/openapi/openapi.yaml) описывает HTTP-контракты; эта страница объясняет интеграцию, не дублируя параметры и схемы всех endpoint.

## Клиент

В frontend/src/shared/api находится общий клиент: URL и query параметры, сериализация тела, fetch transport с credentials: same-origin, обработка статусов, отмена через AbortSignal, декодирование JSON, текста и бинарных ответов. Тип ApiResult разделяет успешные данные и ошибку. Типы OpenAPI генерируются командой pnpm --dir frontend generate:api в shared/api/generated/openapi.ts. Feature API-адаптеры используют общий транспорт.

TanStack Query управляет загрузкой данных и обновлением cache; сервер выполняет бизнес-операцию и возвращает результат. При 401 защищённого запроса общий обработчик сбрасывает session cache и удаляет пользовательские queries. Роли из UI не используются как источник полномочий.

## Примеры групп API

| Группа | Назначение |
| --- | --- |
| /api/health | Проверка HTTP-сервиса |
| /api/auth | Вход, регистрация, выход и проверка сессии |
| /downloads | Создание и просмотр заданий, очередь и источники |
| /files | Список и операции с файлами |
| /tags, /api/catalog | Теги, обложки и поиск по каталогам |
| /lyrics | Чтение, поиск и изменение текстов |
| /api/radar | Лента, артисты, релизы и управление сканированием |
| /api/stream | Защищённое аудио для предусмотренных сценариев |

Полный список актуальных маршрутов определяется router.go и RegisterRoutes модулей; для точного запроса используйте OpenAPI. В частности, /downloads использует content negotiation для HTML и JSON. Клиент не должен обрабатывать HTML shell как успешный JSON.

## Пример операции

```mermaid
sequenceDiagram
    participant B as Browser
    participant API as Go HTTP API
    participant AUTH as Account lookup
    participant Q as Downloader
    participant DB as SQLite
    B->>API: Create download + session cookie
    API->>AUTH: Verify token and load current user
    AUTH-->>API: Principal
    API->>Q: Create job for principal
    Q->>DB: Save queued job
    Q-->>API: Job result
    API-->>B: JSON response
    loop UI refresh
      B->>API: Read queue
      API->>Q: Read authorized snapshots
      API-->>B: Status and progress
    end
```

Длительная обработка не требует удерживать запрос создания задачи открытым до завершения загрузки. Ошибка HTTP-запроса, состояние job и результат обработки отдельной дорожки — разные уровни диагностики.

Источники: [client.ts](../../frontend/src/shared/api/client.ts), [transport.ts](../../frontend/src/shared/api/transport.ts), [package.json](../../frontend/package.json), [router.go](../../internal/api/router.go), [загрузчик](../../internal/features/downloader/feature.go), [авторизация](accounts.md).
