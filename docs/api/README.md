# HTTP API

[OpenAPI](openapi/openapi.yaml) хранит методы, пути, параметры, заголовки и схемы, сверенные с роутером Chi и обработчиками базового коммита `2220e82` и перепроверенные по изменениям `develop` до `7afcb45` (добавлены `cleanup_pending` в `DownloadJob` и статусы незавершённой очистки в очередях загрузки). Frontend-маршруты `/`, `/app/*` и `/music-assets/*` исключены из проверки API; `x-chi-path` задаёт wildcard-путь Chi.

Проверка `doccheck` (`TestOpenAPIRoutes`) сверяет маршруты Chi и OpenAPI, включая алиасы. Удалённые в KEX-38 маршруты глобального плеера и поиска в контракте отсутствуют.

- [Загрузки и очередь](downloads.md)
- [Библиотека и теги](library-and-tags.md)
- [Аудит и радар](audit-and-radar.md)
- [Разбор расхождений API](divergences.md)
