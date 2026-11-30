# HTTP API

[OpenAPI](openapi/openapi.yaml) хранит актуальные методы, пути, параметры, заголовки и схемы, сверенные с роутером Chi и обработчиками коммита `2220e82`. Служебные статические ресурсы и главная страница исключены из проверки API. `x-chi-path` хранит исходное представление wildcard-пути Chi. Проверка `doccheck` сравнивает маршруты без завершающего слеша и отклоняет `x-contract-status: route-only` и операции без описанных ответов.

- [Загрузки и очередь](downloads.md)
- [Библиотека и теги](library-and-tags.md)
- [Аудит и радар](audit-and-radar.md)
- [Зафиксированные расхождения API](../plans/backlog/api-contract-divergences.md)
- [Отчёт сверки HTTP-контрактов](../archive/plans/api-contracts.md)
