# Архитектура Music Service

Описание фактической реализации main на [коммите 2682f3933078](https://github.com/kex1tu/music_service/commit/2682f3933078d787e18587cfb962af80ddc85787). Music Service (Music Manager в интерфейсе) — модульный монолит Go с React SPA, локальной SQLite и файловой медиатекой.

| Документ | Область |
| --- | --- |
| [Общая архитектура](overview.md) | Контекст, компоненты и потоки данных |
| [Backend](backend.md) | Go, модули, сервисы, зависимости и фоновые задачи |
| [Frontend](frontend.md) | React, маршрутизация и состояние |
| [HTTP-взаимодействие](http-api.md) | Запросы, ответы, контракт и авторизация |
| [Загрузки](downloads.md) | Resolver, очередь, staging и обработка аудио |
| [Медиатека и индекс](library-and-index.md) | Файлы, Scanner, Organizer и TagEditor |
| [Аудит и радар](audit-and-radar.md) | Проверки качества и внешние каталоги |
| [Аккаунты и роли](accounts.md) | Регистрация, сессии, владение и RBAC |
| [Безопасность файлов](security.md) | PathSandbox, безопасный файловый доступ |
| [Хранение](storage.md) | SQLite и файловая система |
| [Развёртывание](deployment.md) | Сборка, reverse proxy, systemd и Docker |

HTTP-контракты: [OpenAPI](../api/openapi/openapi.yaml). Документация описывает код, а не планы разработки или настройки конкретного работающего сервера.
