# Backend на Go

Backend — один процесс с HTTP-сервером Chi, функциональными модулями и общими сервисами. Composition root [cmd/server/main.go](../../cmd/server/main.go) создаёт зависимости и передаёт их в модули; Go-пакеты не являются отдельными развёртываемыми микросервисами.

## Функциональные модули

| Пакет | Ответственность |
| --- | --- |
| [accounts](../../internal/features/accounts/) | HTTP-авторизация, регистрация, сессии, хранение пользователей и bootstrap администратора |
| [downloader](../../internal/features/downloader/) | Preflight, очередь, выбор источников, worker, загрузка, staging |
| [filemanager](../../internal/features/filemanager/) | Список папок, операции с файлами, аудиопоток, повторная загрузка |
| [tageditor](../../internal/features/tageditor/) | Чтение и запись ID3, обложки, каталоги, импорт и редактирование |
| [audit](../../internal/features/audit/) | Сводки, классификация проблем, исправления, анализ цензуры |
| [radar](../../internal/features/radar/) | HTTP-доступ к подпискам, каталожным релизам и сканированию |
| [lyrics](../../internal/features/lyrics/) | HTTP-доступ к поиску, чтению и изменению текстов |

Модули используют Module/RegisterRoutes, Service и Repository там, где это предусмотрено конкретным пакетом. Accounts и lyrics содержат свои HTTP-обработчики, а router регистрирует их маршруты с прежними middleware и RBAC. Production composition root передаёт feature-модули явно; альтернативные маршруты старых TagHandler, FileHandler и RadarHandler удалены. Старые пакеты `internal/api/handlers/` и `internal/services/downloader/` удалены: HTTP-операции реализуются в feature-модулях, а общий медиа-пайплайн остаётся в services. Регрессионные проверки анализатора тегов, дискографии и состояния загрузок перенесены в актуальные пакеты.

## Общие сервисы

| Пакет | Функция |
| --- | --- |
| [resolver](../../internal/services/resolver/) | Каталоги, метаданные, кандидаты и сопоставление |
| [downloadmedia](../../internal/services/downloadmedia/) / [downloadstaging](../../internal/services/downloadstaging/) | Анализ, обработка медиа и staging |
| [scanner](../../internal/services/scanner/) | Индексация, watcher, согласование изменений |
| [organizer](../../internal/services/organizer/) | Раскладка и операции с файлами и sidecars |
| [lyrics](../../internal/services/lyrics/) | Чтение, поиск и сохранение текстов |
| [radar](../../internal/services/radar/) | Фоновый обход каталогов и сопоставление |
| [censorcheck](../../internal/services/censorcheck/) | Анализ аудио и опциональные облачные поставщики |

## Поток запроса

```mermaid
sequenceDiagram
    participant UI as React
    participant R as Chi router
    participant M as Module handler
    participant S as Feature service
    participant D as Repository / DAL
    UI->>R: HTTP request + cookie
    R->>R: Session / RBAC middleware
    R->>M: Routed request
    M->>M: Decode and validate
    M->>S: Domain operation
    S->>D: Parameterized SQL when needed
    D-->>S: Result
    S-->>M: Data or error
    M-->>UI: HTTP response
```

Это типовой путь, а не обязательный шаблон для всех обработчиков: сервис может обращаться к файловой песочнице, каталогу или внешнему медиапроцессу. Внутренние интерфейсы и адаптеры связывают загрузчик, organizer и scanner без HTTP-вызовов между пакетами.

## Запуск и фоновые задачи

Composition root загружает конфигурацию, открывает отдельные файловые песочницы, вызывает `db.Open`, создаёт repository и сервисы. `db.Open` открывает SQLite через `database/sql` и драйвер `modernc.org/sqlite`, включает `journal_mode=WAL`, `busy_timeout=5000`, `synchronous=NORMAL` и `foreign_keys=ON`; пул ограничен 10 открытыми и 5 простаивающими соединениями, срок жизни соединения — один час. Затем вызывается `initializeSchema` из [schema.go](../../internal/db/schema.go):

- Новая пустая БД (`user_version = 0`, пользовательских объектов нет) инициализируется в транзакции `BEGIN IMMEDIATE`: в SQLite выполняется встроенный через `go:embed` [schema.sql](../../internal/db/schema.sql) версии 17. После создания проверяются обязательные таблицы, индексы и триггеры, затем выполняются `PRAGMA foreign_key_check` и `PRAGMA integrity_check`, после чего транзакция фиксируется.
- Существующая БД принимается только при `user_version = 17` и наличии обязательных таблиц, индексов и триггеров. Для неё выполняется проверка схемы, но DDL и преобразование данных не запускаются.
- БД другой версии, а также непустая БД с `user_version = 0`, отклоняется. Автоматические миграции отключены.

Downloader восстанавливает очередь и запускает workers/cleaner; Scanner запускает восстановление индекса и watcher; Radar запускает периодическое сканирование. HTTP-сервер получает собранные зависимости. При завершении по сигналу приложение отменяет контекст, выполняет HTTP Shutdown и закрывает ресурсы согласно реализации main.

Глобальная конкурентность загрузок задаётся конфигурацией. SQLite WAL допускает параллельных читателей, но сериализует запись. Файловые операции и SQL не образуют одну общую транзакцию; восстановление согласованности описано в [медиатеке](library-and-index.md).

Источники: [main.go](../../cmd/server/main.go), [router.go](../../internal/api/router.go), [sqlite.go](../../internal/db/sqlite.go), [workers.go](../../internal/features/downloader/workers.go).
