# Проверки проекта

Базовый набор:

```sh
go test -v ./...
go test -race ./...
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/music-manager ./cmd/server
```

Нагрузочный тест SQLite WAL сохраняет лимит 5 секунд в обычной сборке и использует 30 секунд при `-race` из-за накладных расходов инструментирования. Объём нагрузки и проверки ошибок не меняются.

Тесты используют временные каталоги, изолированную SQLite и заглушки HTTP (реальные сетевые вызовы запрещены). Проверки документации и OpenAPI запускаются командой `go test -v ./internal/doccheck ./internal/api -run "TestDocumentation|TestOpenAPI"`.

## Матрица проверок по типу изменения

| Тип изменения | Обязательные проверки |
|---|---|
| Конкурентная очередь и многопоточность (`downloader`, фоновые задачи `audit`) | `go test -v -race` по затронутым пакетам (и полный `-race` при изменении общих блокировок/синхронизации) |
| Миграции и схема SQLite (`internal/db/`) | Проверка обновления с предыдущих версий схемы, `PRAGMA integrity_check` / `foreign_key_check` и сохранности данных |
| Пользовательский интерфейс (`frontend/`) | Vitest и Playwright в Chromium через Vite с mocked API; browser suite не запускает production Go server и отдельную SQLite-базу. Backend-контракты проверяются Go tests; при адаптивных правках проверяются целевые viewport (ПК 1920×1080 и мобильные ширины 360, 390, 412, 430 CSS px) |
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

Baseline включает проверку diff и секретов (Gitleaks), Go suite/vet, race для Sandbox/SafeFS и полный `go test -race -count=1 ./...`, Doccheck, генерацию и сравнение OpenAPI-типов, штатный production build с typecheck/ESLint/Vitest и один React/Vite Playwright suite с mocked API (без production Go server и отдельной SQLite-фикстуры). В CI дополнительно обязательны actionlint и автономные тесты скриптов. Gitleaks и actionlint устанавливаются в runner зафиксированными версиями; локально установить их отдельно. Для базового режима требуется корректная база сравнения; незакоммиченные новые файлы нужно добавить в индекс перед сканированием. Режимы не отменяют проверки по матрице для конкретной задачи.

Baseline и full проверяют JSON-отчёт единственного запуска Playwright: executed считается как passed + failed + skipped + flaky, поэтому ноль успешных при ненулевых падениях не принимается за отсутствие отчёта. Неожиданный skipped, отсутствие выполненных тестов, отсутствующий или некорректный отчёт, unexpected failure и flaky блокируют проверку. Счётчики executed/passed/failed/skipped/flaky выводятся в консоль и Job Summary, исходный ненулевой exit code сохраняется, подробный отчёт остаётся в приватном каталоге логов. Full дополнительно требует обнаруживаемые Playwright-тесты account, audit, radar и доступности (axe); наличие файлов не доказывает полноту покрытия. По утверждённому KEX-15 общий reusable CI запускает `full`, включая проверку перед ручным деплоем. Для Browser браузер Chromium устанавливается по версии Playwright из `frontend/pnpm-lock.yaml`; локальная проверка использовала соответствующий Chrome for Testing 159.0.8154.6. Эталонные изображения и snapshot-сравнение не применяются. Ручная приёмка внешнего вида, screen reader и физических мобильных устройств остаётся отдельной.

При PR проверяется merge-коммит относительно SHA базовой ветки из события, при push — относительно предыдущего SHA события. При ручном CI рабочей ветки по умолчанию используется merge-base с origin/develop, для develop/main — первый родитель; можно явно передать полный ancestor SHA. Нулевой, отсутствующий, не являющийся предком или равный HEAD SHA блокирует автоматическую проверку вместо тихого пропуска diff. Сохраняется DOCS_CHANGED_PATHS.

Ручной запуск (после регистрации workflow в main):

```sh
gh workflow run ci.yml --ref develop
gh workflow run ci.yml --ref feat/example -f base_sha=<полный-ancestor-SHA>
```

Ручной CI не заменяет обязательные статусы PR. CI отменяет устаревшие запуски одной группы, а не работающий deploy. Сводка проверок появляется в Actions Job Summary; приватные временные логи сканера секретов не публикуются.

Runner сохраняет umask вызывающего процесса для тестов и сборки. Временный каталог логов имеет права 0700, файлы журналов — 0600; при сбое Go в консоль выводятся ограниченные фрагменты вокруг ошибок, а содержимое журнала сканера секретов не выводится.

Регрессии KEX-34: тесты organizer моделируют подмену исходного/сохраняемого файла, коллизию публикации sidecar, частичное перемещение и публикацию, коллизию отката; scanner проверяет восстановление индекса после отказа SQLite. Исторические Legacy UI-тесты KEX-34 не входят в React-only CI; Backend-поведение дубликатов проверяют Go-тесты.

KEX-34: тесты имитируют конкурентные Save/Delete Lyrics в финальном cleanup, HTTP 409 и отказ cleanup; scanner повторно открывает SQLite с сохранённым состоянием прерванного слияния на трёх стадиях. Дополнительно тест organizer аварийно завершает дочерний тестовый процесс внутри реальной файловой транзакции на трёх стадиях и проверяет сохранность staged-файлов после выхода; scanner fixture отдельно проверяет восстановление SQLite.

Сценарии разрешения дубликатов остаются в Go-тестах `internal/features/audit/duplicate_safety_test.go` и React Playwright `frontend/tests/audit.spec.ts`. Старый отдельный Legacy browser job не входит в CI после удаления Legacy frontend. Production binary smoke включён в обязательную сборку; он проверяет React routes/assets и отсутствие Legacy entrypoints.



Изолированные экспериментальные workflow KEX-35 и вспомогательные файлы Playwright benchmark удалены после завершения эксперимента. Основной CI сохраняет полный Playwright suite, три Go Race shards, `ci_race_benchmark.py`, веса и агрегирующий gate. История эксперимента доступна в Git.

### Метрики полного CI (KEX-35)

В reusable workflow инструментирование включается только через `VERIFY_METRICS_FILE`. Без параметра метрики не публикуются, но Playwright JSON-отчёт проверяется так же строго, включая SKIP и FLAKY. При включении runner собирает длительность этапов, Go JSON events и package inventory для обычного и race suite, а также JSON counters Playwright. В GitHub Actions публикуется только нормализованный JSON-отчёт и краткая сводка; сырые Go JSON events, Playwright suite details и приватные логи не загружаются. Cache hit Go/pnpm фиксируется отдельно. Package elapsed — длительность выполнения пакета, не чистое время компиляции; cached packages исключаются из TOP-20 свежих наблюдений и не используются как веса sharding. Ошибка/неполнота метрик при включённом инструментировании блокирует этот диагностический запуск, но не меняет режимы baseline/full.

### Параллельные jobs и итоговый gate (KEX-35)

Reusable workflow фиксирует checkout SHA и ancestor SHA в prepare. Prepare дополнительно получает полный inventory через \`go list -race ./...\`, строит детерминированный LPT-план по измеренным длительностям пакетов и публикует attempt-scoped artifact. После него одновременно запускаются static (diff, Gitleaks, Go vet, Doccheck, actionlint и автономные тесты runner), backend (Go tests), sandbox (отдельный Sandbox/SafeFS job), три Go Race shards, build (production build), api (API types), browser (Playwright) и docker (production image build + full Docker Compose application acceptance: Compose config, runtime dependencies, non-root/read-only rootfs, real /api/health, embedded React assets/deep links, auth bootstrap/register/login/RBAC, SQLite persistence after restart/recreate, SafeFS media rename/delete, staging writes, FFmpeg/ffprobe, yt-dlp/Deno runtime and graceful SIGTERM, plus image-layer secret scan). KEX-40 is integrated; app/auth smoke uses the actual bootstrap and DB-backed account contract. Каждый Race shard сверяет live inventory с планом и выполняет назначенные пакеты командой \`go test -race -count=1\`; исключения пакетов и деление тестов внутри пакета не допускаются. Общая настройка инструментов находится в [composite action](../../.github/actions/ci-setup/action.yml); версии и frozen-lockfile сохранены. Независимые jobs не разделяют рабочий каталог.

Локальные режимы остаются последовательными; для диагностики отдельной группы можно выполнить, например:

```sh
bash scripts/verify.sh baseline --base origin/develop --group race
bash scripts/verify.sh baseline --base origin/develop --group race_shards
python3 -B scripts/test_ci_race_benchmark.py
python3 -B scripts/test_ci_gate.py
```

Группы static/backend/race/race_shards/build/api/browser/docker — частичная проверка, не самостоятельное подтверждение baseline/full. Локальный \`verify.sh\` сохраняет последовательный полный Go Race: группа \`race\` проверяет Sandbox/SafeFS, группа \`race_shards\` — весь \`go test -race -count=1 ./...\`. В CI race и race_shards разделены: Sandbox/SafeFS остаётся отдельной обязательной проверкой, Go Race выполняется тремя независимыми jobs.

Обычные группы публикуют отдельные нормализованные metrics artifacts с идентификатором run/attempt. Каждый Go Race shard публикует отдельный отчёт с run, attempt, commit SHA, digest плана, индексом shard, полным назначенным набором пакетов, package/test outcomes и длительностью. Gate сохраняет имя проверки Verify & build и через always() проверяет точный набор required jobs, только success, identity плана, соответствие SHA, режима и группы, полный набор этапов, отсутствие ошибок отчётов, полный Go package inventory без пропусков/дубликатов, отсутствие cached test results и Playwright counters (0 FAIL/SKIP/FLAKY). При пропуске, отмене, падении, отсутствии отчёта или хотя бы одного shard общий gate не может стать успешным. После интеграции KEX-15 reusable workflow использует full; gate поддерживает оба набора (20/21 этапов: baseline/full) и fail-closed проверяет обязательный Docker report.

Повторные запуски Race: артефакты привязаны к одному workflow run и commit SHA. Gate выбирает последний attempt для каждого shard; более ранний успешный shard можно повторно использовать при частичном rerun, но более поздний FAIL/CANCELLED или отсутствие отчёта блокирует gate. План и все отчёты должны иметь одинаковый digest. Если артефакт истёк, план/отчёт не найден или digest отличается, gate закрывается fail-closed; повторить все jobs.

Build сначала публикует **кандидат**, а не проверенный релизный артефакт. Его production smoke запускается в build job. Gate проверяет все обязательные отчёты, SHA256 кандидата и только после успеха всех проверок публикует music-manager-bin с существующими outputs commit_sha/binary_sha256/artifact_name. Deploy workflow и concurrency не меняются. При повторном запуске неуспешных jobs допустимо использовать точные артефакты успешных jobs той же серии run, с тем же SHA и не более поздним attempt; если артефакты истекли или outputs недоступны, повторить все jobs. Отдельно измерять время wall-clock и суммарные runner-minutes: запуск нескольких runners повторяет часть подготовки и Go compilation.

KEX-15: `TestBatchCoversCancelKeepsWorkerReservedUntilExit` использует реальную временную SQLite и управляемый mock iTunes provider. Отмена HTTP-запроса не останавливает worker; явная отмена блокирует новый запуск до выхода старого worker, даже если provider ещё не вернулся. Сценарий использует каналы и ограниченное ожидание выхода, а не случайные задержки.

KEX-15: `TestBatchCoversSelectsAll1001MissingAlbums` проверяет реальную SQLite-выборку и полный размер очереди, не выполняя 1001 сетевой запрос. `TestBatchCoversReportsSidecarWriteFailure` проверяет частичный отказ записи в каталог вместо JPEG, сохранение успешного sidecar и исходных тегов, отсутствие публикации общей обложки и failed в состоянии worker.

KEX-15: общий axe helper используется не только на пустых страницах, но и в сценариях с выбранным дубликатом, цензурой/аудиоошибкой, частичным результатом, 401/404/409/500, восстановлением списка и реальными формами/подтверждениями радара. Поведенческие проверки ловушки фокуса идут в обе стороны; закрытие управляемых диалогов радара возвращает фокус на исходную кнопку, если она ещё существует и доступна. Native confirm и screen reader требуют отдельной ручной оценки.

При падении Playwright runner выводит ограниченный контекст ошибок line reporter и финальную сводку, даже если после ошибки прошло много успешных сценариев. JSON-отчёт остаётся приватным; исходный exit code и запрет пропусков сохраняются. Регрессия `test_e2e_failure_context_survives_later_progress` проверяет сохранение диагностики после 100 строк прогресса.

KEX-15: регрессия `radar primary action keeps contrast when progress enables it with normal motion` удерживает ответ progress до явного освобождения, проверяет disabled/hover, отсутствие интерполяции фона primary при смене контрастной палитры и axe с обычной анимацией до и после разблокировки. Проверка не отключает правила WCAG и не использует искусственные паузы.


### Проверка конкурентных регрессий KEX-15

Профильные проверки выполняются на временной SQLite и синтетических MP3, с mock HTTP, без реальной медиатеки. Для гонок используйте канальные барьеры у границы операции (а не задержки для имитации порядка). Для отказа cleanup — детерминированный SQLite trigger. Пример профильного прогона перед `full`:

```bash
go test -race ./internal/features/downloader ./internal/features/audit ./internal/api ./internal/services/organizer ./internal/features/tageditor \
  -run 'TestBackfillReservation|TestNavidromeCoverAndEditor|TestCatalogCover|TestBackfillCoverUsesLiteral|TestCensorshipReevaluation|TestContract_AuditVersionedWrites|TestMoveAlbumIntoLiteralEditionAndTrackPaths|TestBatchEditTags_ConditionalCoverAndPartialAliasContract'
bash scripts/verify.sh full --base origin/develop
```

Команды являются инструкцией, а не заявлением об их успешном запуске. Уменьшенный CSS viewport и увеличенный resolved font-size в Playwright проверяют reflow и увеличение текста, но не реальный zoom браузера, системную клавиатуру, физическое устройство, safe-area или screen reader. В отчёте различайте исторический зелёный SHA, новые ожидающие CI тесты и ручные NOT VERIFIED.

Реальный backfill importer проверяйте `TestBackfillReservationThroughRealImport`: только внешний каталог засевается SQL, локальное presence обновляется production scanner после organizer move. Проверяются READY/PARTIAL_READY, частичный отказ, bytes аудио, LRC, сохранение reservation при ошибке cleanup, индекс и повторная admission. `TestMoveAlbumIntoLiteralEditionAndTrackPaths` проверяет буквальные имена с %25/%2F/%2e и отсутствие подмены локального файла staging-двойником. `TestBatchEditTags_ConditionalCoverAndPartialAliasContract` проверяет оба alias, отсутствие изменений при 400 и HTTP 207 при отказе общей обложки. В `frontend/tests/library.spec.ts` поздние save/search ответы удерживаются управляемым Promise-барьером, ошибки 404/409/500/network сохраняют draft, а заполненная панель lyrics проверяется на 11 ширинах и axe с keyboard tabs. Это перечень тестов, не заявление об исполнении на любом HEAD. Актуальная [матрица FR, 31 замечания и 12 критериев](../plans/frontend-redesign/kex-15-frontend-acceptance.md) содержит SHA/CI и ручные ограничения.

### Удаление прежней реализации backend

Старые пакеты handlers и services/downloader заменены уже действующими feature-модулями. Проверки HTTP/RBAC выполняются через production router и feature/contract tests. Дополнительно перенесены тесты анализа тегов, Yandex-дискографии (включая HTTP 451), состояния задач и fallback метаданных одиночного трека. Исторический синхронный выбор источника и отдельный JobManager больше не являются контрактами; текущий worker использует очередь и сохранённый выбор. Сводный прогресс снова взвешивается по числу треков как в прежнем загрузчике: вес задачи равен `max(1, TotalTracks)`, в том числе для задач с ещё неизвестным треклистом. Фактические счётчики треков и RBAC не меняются. Тесты `TestQueueSummaryWeightedProgress` и `TestQueueSummaryUnknownTrackCount` проверяют общую и пользовательскую сводки. Перед слиянием необходимы полный CI и проверка эквивалентности оставшихся регрессий.
