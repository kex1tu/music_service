# Сквозные тесты рабочих модулей API

- **Статус:** `active` (изменения вынесены в отдельное рабочее дерево `../mm-api-integration` на ветке `feat/api-integration` от `develop`; требуют согласования с `contract_harness_test.go` и интеграции в `develop`).
- **Цель и затронутые ID:** `API-01` (связанные: `DL-02`, `DL-08`, `DL-09`, `DL-10`).
- **Существенные границы:** сквозная HTTP-проверка рабочего цикла загрузчика через те же feature-модули, что использует `main`, и удаление устаревших fallback-маршрутов `DownloadHandler` и старого пути повторной загрузки в `filemanager` при сохранении публичных URL и алиасов.

## Фактическая реализация (в рабочем дереве)

- Добавлен `internal/api/downloader_integration_test.go` (предпросмотр релиза, выбор дорожек, очередь, повторная загрузка и подтверждение импорта с сохранением исходника до принятия, с изолированной SQLite, песочницами и замоканными каталогами).
- Удалена резервная маршрутизация `DownloadHandler` в `internal/api/router.go` и старый путь повторного скачивания (`JobCreator`/`SourceFinder`) в `cmd/server/main.go`, `internal/features/filemanager/{interfaces.go,redownload.go,service.go}`.
- Обновлены `internal/api/{integration_test.go,e2e_user_journey_test.go,router_test.go}` и `internal/features/filemanager/{feature_test.go,audit_regression_test.go}`.

## Оставшаяся приёмка и интеграция

1. Выделить только файлы этой задачи в отдельную ветку/worktree от актуальной `develop`.
2. **Интеграционное согласование:** после включения `contract_*_test.go` обновить `internal/api/contract_harness_test.go`, где в `filemanager.ServiceConfig` передаются удаляемые поля `JobCreator` и `SourceFinder`.
3. По матрице `testing.md` прогнать `go test -v ./...`, `go test -race` для конкурентной очереди и API (`internal/api`, `internal/features/downloader`, `internal/features/filemanager`), `TestOpenAPIRoutes` и `TestContract_*` (подтвердив сохранение всех маршрутов и алиасов), а также сборку `bin/music-manager`.
4. Проверить актуальность [обзора архитектуры](../../architecture/overview.md) и оформить PR в `develop`.

[Исторический контекст (`f99429a`)](https://github.com/kex1tu/music_service/blob/f99429aee15d69a6ad43ba4098b2922dc7ffdab5/PROGRESS.md)
