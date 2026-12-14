# Архитектура Music Service

Описание фактической реализации main на [коммите 18ee93e](https://github.com/kex1tu/music_service/commit/18ee93e2d515d9d2629ba412b023a9af1f80b488). Music Service — модульный монолит Go с React SPA, локальной SQLite и файловой медиатекой.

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
