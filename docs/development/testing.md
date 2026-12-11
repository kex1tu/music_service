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

KEX-34: тесты имитируют конкурентные Save/Delete Lyrics в финальном cleanup, HTTP 409 и отказ cleanup; scanner повторно открывает SQLite с сохранённым состоянием прерванного слияния на трёх стадиях. Дополнительно тест organizer аварийно завершает дочерний тестовый процесс внутри реальной файловой транзакции на трёх стадиях и проверяет сохранность staged-файлов после выхода; scanner fixture отдельно проверяет восстановление SQLite.

Baseline теперь дополнительно запускает `bash scripts/test-legacy-duplicates.sh`: отдельный реальный браузер на локальном production-бинарнике, временная SQLite и два синтетических MP3-набора. Три заранее сгенерированных тона проверяются по SHA-256 перед копированием в изолированную медиатеку; установка FFmpeg в этом CI job не требуется. Проверяются отказ для разных записей, успешное слияние одинаковых и перенос уникального LRC; API не подменяется. Временная конфигурация не наследует production-секреты. Legacy UI использует существующие CDN-ресурсы, доступ к ним требуется для браузерного теста.

Legacy E2E проверяет доступность кнопки подтверждения перед кликом (без force) для обеих групп. Vitest отдельно проверяет начальное состояние общего флага подтверждения, защиту от повторного запроса и возможность повторить операцию после сетевой ошибки.


### Метрики полного CI (KEX-35)

В reusable workflow инструментирование включается только через `VERIFY_METRICS_FILE`. При выключенном параметре существующие команды и режимы verify.sh остаются без изменений. При включении runner собирает длительность этапов, Go JSON events и package inventory для обычного и race suite, а также JSON counters Playwright. В GitHub Actions публикуется только нормализованный JSON-отчёт и краткая сводка; сырые Go JSON events, Playwright suite details и приватные логи не загружаются. Cache hit Go/pnpm фиксируется отдельно. Package elapsed — длительность выполнения пакета, не чистое время компиляции; cached packages исключаются из TOP-20 свежих наблюдений и не используются как веса sharding. Ошибка/неполнота метрик при включённом инструментировании блокирует этот диагностический запуск, но не меняет режимы baseline/full.

### Параллельные jobs и итоговый gate (KEX-35)

Reusable workflow фиксирует checkout SHA и ancestor SHA в prepare. Prepare дополнительно получает полный inventory через \`go list -race ./...\`, строит детерминированный LPT-план по измеренным длительностям пакетов и публикует attempt-scoped artifact. После него одновременно запускаются static (diff, Gitleaks, Go vet, Doccheck, actionlint и автономные тесты runner), backend (Go tests), sandbox (отдельный Sandbox/SafeFS job), три Go Race shards, build (production build), api (API types) и browser (Playwright). Каждый Race shard сверяет live inventory с планом и выполняет назначенные пакеты командой \`go test -race -count=1\`; исключения пакетов и деление тестов внутри пакета не допускаются. Legacy duplicates зависит только от prepare и build. Общая настройка инструментов находится в [composite action](../../.github/actions/ci-setup/action.yml); версии и frozen-lockfile сохранены. Независимые jobs не разделяют рабочий каталог.

Локальные режимы остаются последовательными; для диагностики отдельной группы можно выполнить, например:

```sh
bash scripts/verify.sh baseline --base origin/develop --group race
bash scripts/verify.sh baseline --base origin/develop --group race_shards
python3 -B scripts/test_ci_race_benchmark.py
python3 -B scripts/test_ci_gate.py
```

Группы static/backend/race/race_shards/build/api/browser/legacy — частичная проверка, не самостоятельное подтверждение baseline/full. Локальный \`verify.sh\` сохраняет последовательный полный Go Race: группа \`race\` проверяет Sandbox/SafeFS, группа \`race_shards\` — весь \`go test -race -count=1 ./...\`. В CI race и race_shards разделены: Sandbox/SafeFS остаётся отдельной обязательной проверкой, Go Race выполняется тремя независимыми jobs.

Обычные группы публикуют отдельные нормализованные metrics artifacts с идентификатором run/attempt. Каждый Go Race shard публикует отдельный отчёт с run, attempt, commit SHA, digest плана, индексом shard, полным назначенным набором пакетов, package/test outcomes и длительностью. Gate сохраняет имя проверки Verify & build и через always() проверяет точный набор required jobs, только success, identity плана, соответствие SHA, режима и группы, полный набор этапов, отсутствие ошибок отчётов, полный Go package inventory без пропусков/дубликатов, отсутствие cached test results и Playwright counters (0 FAIL/SKIP/FLAKY). При пропуске, отмене, падении, отсутствии отчёта или хотя бы одного shard общий gate не может стать успешным. Текущий workflow остаётся baseline до интеграции и согласованной full-приёмки KEX-15; gate поддерживает оба набора (12/13 этапов).

Повторные запуски Race: артефакты привязаны к одному workflow run и commit SHA. Gate выбирает последний attempt для каждого shard; более ранний успешный shard можно повторно использовать при частичном rerun, но более поздний FAIL/CANCELLED или отсутствие отчёта блокирует gate. План и все отчёты должны иметь одинаковый digest. Если артефакт истёк, план/отчёт не найден или digest отличается, gate закрывается fail-closed; повторить все jobs.

Build сначала публикует **кандидат**, а не проверенный релизный артефакт. Legacy job скачивает ровно этот кандидат, сверяет commit и SHA256 и запускает прежние тесты. Gate сверяет те же идентификаторы, повторно проверяет SHA256 и только после успеха всех проверок публикует music-manager-bin с существующими outputs commit_sha/binary_sha256/artifact_name. Deploy workflow и concurrency не меняются. При повторном запуске неуспешных jobs допустимо использовать точные артефакты успешных jobs той же серии run, с тем же SHA и не более поздним attempt; если артефакты истекли или outputs недоступны, повторить все jobs. Отдельно измерять время wall-clock и суммарные runner-minutes: запуск нескольких runners повторяет часть подготовки и Go compilation.
