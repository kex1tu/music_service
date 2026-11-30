# Проверки проекта

Базовый набор:

```sh
go test -v ./...
go test -race ./...
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/music-manager cmd/server/main.go
```

Тесты используют временные каталоги, изолированную SQLite и заглушки HTTP (реальные сетевые вызовы запрещены). Проверки документации и OpenAPI запускаются командой `go test -v ./internal/doccheck ./internal/api -run "TestDocumentation|TestOpenAPI"`.

## Матрица проверок по типу изменения

| Тип изменения | Обязательные проверки |
|---|---|
| Конкурентная очередь и многопоточность (`downloader`, фоновые задачи `audit`) | `go test -v -race` по затронутым пакетам (и полный `-race` при изменении общих блокировок/синхронизации) |
| Миграции и схема SQLite (`internal/db/`) | Проверка обновления с предыдущих версий схемы, `PRAGMA integrity_check` / `foreign_key_check` и сохранности данных |
| Пользовательский интерфейс (`web/`) | `go test -v ./web/...` и прохождение затронутого сценария в реальном браузере ([Playwright](../../scripts/playwright/README.md)), включая целевые viewport (ПК 1920×1080 и мобильные ширины 360, 390, 412, 430 CSS px при адаптивных правках) |
| HTTP API и маршруты (`internal/api/`, `internal/features/*/handlers.go`) | Проверка запроса и ответа через рабочий роутер (`NewRouter` с feature-модулями) и `TestOpenAPIRoutes` |
| Файловая безопасность, ID3 и индекс (`PathSandbox`, `id3`, `scanner`, `organizer`) | Целевые тесты traversal (`../../`, null-byte, симлинки), устойчивости ID3 и сходимости индекса до/после `ScanAll` |
| Только документация (`.md` и `docs/development/docs-map.json`, без правок Go-кода, шаблонов, JS/CSS, скриптов, конфигурации и GitHub Actions) | `go test -v ./internal/doccheck ./internal/api -run "TestDocumentation|TestOpenAPI"` и `git diff --check`; полный прогон `go test -v ./...` и сборка бинарника не требуются (при правках в `docs/api/openapi/` дополнительно запускаются контрактные тесты API) |

Завершение любой правки кода, шаблонов, скриптов или workflow дополнительно требует `go test -v ./...` и сборки `bin/music-manager`.
