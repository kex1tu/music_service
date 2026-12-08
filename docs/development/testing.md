# Проверки проекта

Базовый набор:

```sh
go test -v ./...
go test -race ./...
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/music-manager cmd/server/main.go
```

Нагрузочный тест SQLite WAL сохраняет лимит 5 секунд в обычной сборке и использует 30 секунд при `-race` из-за накладных расходов инструментирования. Объём нагрузки и проверки ошибок не меняются.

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

## Единый runner и CI

После интеграции KEX-33 [CI](../../.github/workflows/ci.yml) и ручной [Deploy](../../.github/workflows/deploy.yml) используют один [workflow проверки](../../.github/workflows/verify.yml), без передачи deployment-секретов в задачи проверки.

```sh
bash scripts/verify.sh quick
bash scripts/verify.sh docs --base origin/develop
bash scripts/verify.sh baseline --base origin/develop
python3 scripts/test_verify.py
python3 scripts/test_ci_base.py
```

Baseline включает проверку diff и секретов (Gitleaks), Go suite/vet, race для Sandbox/SafeFS и полный `go test -race -count=1 ./...`, Doccheck, генерацию и сравнение OpenAPI-типов, штатный production build с typecheck/ESLint/Vitest и полный существующий Playwright. В CI дополнительно обязательны actionlint и автономные тесты скриптов. Gitleaks и actionlint устанавливаются в runner зафиксированными версиями; локально установить их отдельно. Для базового режима требуется корректная база сравнения; незакоммиченные новые файлы нужно добавить в индекс перед сканированием. Режимы не отменяют проверки по матрице для конкретной задачи.

Full дополнительно требует тесты аудита, радара и доступности (axe); наличие файлов не доказывает полноту покрытия. Включение full как обязательного режима — после KEX-15 и отдельного согласования. Нельзя выдавать baseline за завершённую миграцию.

При PR проверяется merge-коммит относительно SHA базовой ветки из события, при push — относительно предыдущего SHA события. При ручном CI рабочей ветки по умолчанию используется merge-base с origin/develop, для develop/main — первый родитель; можно явно передать полный ancestor SHA. Нулевой, отсутствующий, не являющийся предком или равный HEAD SHA блокирует автоматическую проверку вместо тихого пропуска diff. Сохраняется DOCS_CHANGED_PATHS.

Ручной запуск (после регистрации workflow в main):

```sh
gh workflow run ci.yml --ref develop
gh workflow run ci.yml --ref feat/example -f base_sha=<полный-ancestor-SHA>
```

Ручной CI не заменяет обязательные статусы PR. CI отменяет устаревшие запуски одной группы, а не работающий deploy. Сводка проверок появляется в Actions Job Summary; приватные временные логи сканера секретов не публикуются.

Runner сохраняет umask вызывающего процесса для тестов и сборки. Временный каталог логов имеет права 0700, файлы журналов — 0600; при сбое Go в консоль выводятся ограниченные фрагменты вокруг ошибок, а содержимое журнала сканера секретов не выводится.

Регрессии KEX-34: тесты organizer моделируют подмену исходного/сохраняемого файла, коллизию публикации sidecar, частичное перемещение и публикацию, коллизию отката; scanner проверяет восстановление индекса после отказа SQLite. Vitest запускает фактические legacy JS-модули в изолированном контексте с заглушками API; отдельный сценарий реального legacy UI находится в `scripts/playwright/audit.spec.ts` и требует изолированный сервер.

KEX-34: тесты имитируют конкурентные Save/Delete Lyrics в финальном cleanup, HTTP 409 и отказ cleanup; scanner повторно открывает SQLite с сохранённым состоянием прерванного слияния на трёх стадиях. Эти fixture-тесты моделируют crash leftovers, а не убивают реальный процесс.
