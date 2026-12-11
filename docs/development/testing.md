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

Baseline и full проверяют JSON-отчёт фактического запуска Playwright: неожиданный skipped, отсутствие выполненных тестов, отсутствующий или некорректный отчёт и unexpected failure блокируют проверку. Счётчики passed/failed/skipped/flaky выводятся в консоль и Job Summary, исходный ненулевой exit code сохраняется, подробный отчёт остаётся в приватном каталоге логов. Full дополнительно требует обнаруживаемые Playwright-тесты аудита, радара и доступности (axe); наличие файлов не доказывает полноту покрытия. По утверждённому KEX-15 общий reusable CI запускает `full`, включая проверку перед ручным деплоем. Браузер Chromium устанавливается по версии Playwright из `frontend/pnpm-lock.yaml`; локальная проверка использовала соответствующий Chrome for Testing 159.0.8154.6. Эталонные изображения и snapshot-сравнение не применяются. Ручная приёмка внешнего вида, screen reader и физических мобильных устройств остаётся отдельной.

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

Baseline теперь дополнительно запускает `bash scripts/test-legacy-duplicates.sh`: отдельный реальный браузер на локальном production-бинарнике, временная SQLite и два синтетических MP3-набора от FFmpeg. Проверяются отказ для разных записей, успешное слияние одинаковых и перенос уникального LRC; API не подменяется. Временная конфигурация не наследует production-секреты. Legacy UI использует существующие CDN-ресурсы, доступ к ним требуется для браузерного теста.

Legacy E2E проверяет доступность кнопки подтверждения перед кликом (без force) для обеих групп. Vitest отдельно проверяет начальное состояние общего флага подтверждения, защиту от повторного запроса и возможность повторить операцию после сетевой ошибки.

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
