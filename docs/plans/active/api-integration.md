# Сквозные тесты рабочих модулей API

- **Статус:** реализация и локальная приёмка завершены в `../mm-api-integration` (`feat/api-integration`); интеграция в `develop` выполняется через PR.
- **Цель и затронутые ID:** `API-01` (связанные: `DL-02`, `DL-08`, `DL-09`, `DL-10`).
- **Существенные границы:** сквозная HTTP-проверка рабочего цикла загрузчика через те же feature-модули, что использует `main`, и удаление устаревших fallback-маршрутов `DownloadHandler` и старого пути повторной загрузки в `filemanager` при сохранении публичных URL и алиасов.

## Фактическая реализация

- Добавлен `internal/api/downloader_integration_test.go` (предпросмотр релиза, выбор дорожек, очередь, повторная загрузка и подтверждение импорта с сохранением исходника до принятия, с изолированной SQLite, песочницами и замоканными каталогами).
- Удалена резервная маршрутизация `DownloadHandler` в `internal/api/router.go` и старый путь повторного скачивания (`JobCreator`/`SourceFinder`) в `cmd/server/main.go`, `internal/features/filemanager/{interfaces.go,redownload.go,service.go}`.
- Обновлены `internal/api/{contract_harness_test.go,integration_test.go,e2e_user_journey_test.go,router_test.go}` и `internal/features/filemanager/{feature_test.go,audit_regression_test.go}`. Контрактное окружение больше не передаёт удалённые `JobCreator` и `SourceFinder`.

## Результат приёмки

1. `API-01`: `TestOpenAPIRoutes`, все `TestContract_*` и `TestIntegration_DownloaderPublicRoutesRemainProtected` прошли. Проверены публичные методы и алиасы, доступность `GET`/`HEAD /api/health`, формы и ответы, охваченные контрактными тестами.
2. `DL-02`: `TestIntegration_PreflightSelectionUsesProductionQueue` проверил предпросмотр, отклонение неверного выбора и сохранение только выбранной дорожки в очереди.
3. `DL-08`: интеграционный тест проверил сохранение и чтение задачи из SQLite; восстановление очереди после перезапуска отдельно этим изменением не проверялось.
4. `DL-09`: `TestIntegration_RedownloadConfirmationUsesProductionModules` проверил сохранность исходного файла до подтверждения и импорт через рабочие модули. Очистка разных задач отдельно этим изменением не проверялась.
5. `DL-10`: тот же тест проверил успешную замену после подтверждения, сохранение LRC, тегов и индекса, а `TestRedownloadQueueFailurePreservesOriginal` — сохранность исходника при ошибке очереди. Отмена и прерывание обработки отдельно этим изменением не проверялись.
6. `go test -v ./...`, `go test -v ./internal/api -run 'TestOpenAPIRoutes|TestContract_' -count=1`, `go test -race -p 1 ./...`, `CGO_ENABLED=0 go build -ldflags='-s -w' -o bin/music-manager cmd/server/main.go` и `git diff --check` прошли. Первый параллельный `go test -race ./...` завершился таймаутом контекста в `TestSQLite_HighConcurrencyWAL` при конкуренции пакетов; отдельно этот тест с `-race` прошёл, затем прошёл полный прогон с `-p 1`.

[Обзор архитектуры](../../architecture/overview.md), [требования](../../requirements/constraints.md) и [OpenAPI](../../api/openapi/openapi.yaml) остаются актуальными: маршруты и публичные формы не менялись, удалён только резервный внутренний путь.

[Исторический контекст (`f99429a`)](https://github.com/kex1tu/music_service/blob/f99429aee15d69a6ad43ba4098b2922dc7ffdab5/PROGRESS.md)
