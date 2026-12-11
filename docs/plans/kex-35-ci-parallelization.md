# KEX-35 — распараллеливание и оптимизация полного CI

Статус: active. Уровень L; уточнённый план утверждён владельцем 10.12.2026. [Linear KEX-35](https://linear.app/kex1tu/issue/KEX-35/ci-rasparallelit-proverki-i-sokratit-vremya-full-ci-do-5-minut) · [KEX-33: изоляция CI и deploy](kex-33-ci-workflow-isolation.md).

## Цель и границы

Сократить wall-clock полного CI, целевой медианный результат — не более 5 минут, без исключения тестов, уменьшения покрытия, ослабления race detector, безопасности файловых операций или обязательных проверок. Цель является критерием измерения, а не поводом подгонять тесты.

Рабочая ветка: chore/ci-parallelization от develop. KEX-35 разрабатывается параллельно с KEX-15 в отдельной рабочей области; PR #63 и ветка KEX-15 не изменяются. Финальная full-приёмка и сверка конфликтов выполняются после интеграции KEX-15. KEX-16 не входит в scope.

Не менять бизнес-логику, API, БД, медиатеку, frontend-контракты, main, branch protection и production. Не менять deploy workflow или контракт KEX-33. Без Codex, merge и production deploy. Один коммит — одно логическое изменение.

## Исходная линия (10.12.2026)

За семь дней получено 208 уникальных workflow runs разных типов; из них 96 новых CI runs: 21 success, 16 failure, 59 cancelled. Остальные — Documentation и старый CI & Manual Deploy. Для завершённых success/failure CI среднее время workflow по метаданным — около 9:45, P50 — около 9:57, P95 — около 13:14. Метаданные workflow включают подготовку и ожидание, не являются чистым CPU/runtime job.

По шести успешным full CI KEX-15: Verify & build mean 617 с, P50 584 с, P95 733 с; среднее ожидание runner 3,7 с. Внутри verify.sh: Go Race 332 с, Playwright 73 с, Go tests 62 с, установка системных зависимостей 44 с, production build 28 с, Sandbox/SafeFS 16 с. Go Race — главный кандидат на распараллеливание. Исторические запуски выполнены на разных SHA и не являются контрольными повторами.

Пакетные длительности Go пока не собраны. Оценка ускорения до измерения package timings не считается результатом. Исходная линия и новая конфигурация должны сравниваться на одинаковом SHA, с фиксацией cache state, runner, полного набора тестов и суммарных runner-minutes.

## Архитектурные решения

- Независимые проверки выполняются отдельными GitHub-hosted jobs; лёгкие проверки допускается группировать, чтобы не тратить runner на установку окружения.
- Существующие локальные режимы verify.sh сохраняются. Локальная команда и CI используют те же команды и скрипты; CI не подменяет full сокращённым набором.
- Стабильный агрегирующий CI gate ожидает все обязательные jobs и shards. При failure, cancellation, skip, отсутствующем результате или неполном наборе shards gate завершается неуспешно. Проверка branch protection выполняется read-only; настройки защиты не меняются.
- Go package inventory строится из go list с теми же build tags и race mode, что и соответствующий запуск. Shards детерминированы; каждый пакет присутствует ровно один раз. Начальная гипотеза — 3 Go Race shards; сравнить 2/3/4. Go tests начинать с 2 shards только если timings показывают выигрыш.
- Распределение пакетов — по измеренному времени, алгоритм longest-processing-time-first с детерминированной сортировкой и tie-break по import path. Учитывать самый тяжёлый пакет, время подготовки и повторную компиляцию на разных runners. Не делить тесты внутри пакета.
- Playwright использует штатный sharding. Начальная гипотеза — 2 shards; объединять blob reports, проверять discovery и итоговые counters. Сохранять trace/screenshots при ошибках. Никаких skip/fixme/retries для сокрытия нестабильности.
- Cache ключи привязаны к OS/arch/toolchain/lockfile и не подменяют запуск тестов. Отдельно измерять cold/warm cache и runner-minutes.
- PR CI не вызывает deploy. Существующая deploy concurrency и outputs reusable workflow (commit SHA, binary SHA256, artifact name) сохраняются.

## План реализации

### 1. Метрики и базовая линия

- [x] Снять первичную статистику Actions за семь дней и детализацию шести успешных full CI.
- [ ] Добавить wall time этапов verify.sh.
- [ ] Собирать Go JSON events и точный package inventory для обычного и race suite.
- [ ] Отделять свежие package timings от result-cache hits; не использовать cached timings как веса.
- [ ] Публиковать TOP-20 медленных пакетов и верхнеуровневых тестов, Playwright counters и нормализованный JSON artifact без сырых логов и чувствительных данных.
- [ ] Проверить точность метрик на реальном Go toolchain проекта и сравнить inventory с фактическими terminal events.

Коммит: chore(ci): collect verification timing metrics.

### 2. Разделение verify.sh

- [ ] Выделить независимые группы проверок без изменения состава и параметров.
- [ ] Сохранить quick, docs, baseline и full, включая обязательные проверки и существующее окружение.
- [ ] Добавить тесты orchestration и доказать, что без opt-in instrumentation поведение команд не меняется.

Коммит: refactor(ci): extract independent verification groups.

### 3. Параллельные jobs

- [ ] Разделить static checks, Go tests, Go Race, Sandbox/SafeFS, frontend/production build, API types, Playwright и legacy tests.
- [ ] Группировать только лёгкие независимые проверки; не запускать несколько ресурсоёмких процессов на одном runner без измерения.
- [ ] Сначала сохранить Go Race одним job и измерить выигрыш независимых jobs.
- [ ] Ввести fail-closed gate до использования матрицы shards.

Коммит: ci: parallelize independent verification jobs.

### 4. Go Race и Go tests matrix

- [x] Проверить прототип детерминированного sharding и адаптировать к фактическому Go package inventory.
- [x] Сравнить 2/3/4 Go Race shards по wall-clock, максимальной длительности shard, компиляции и runner-minutes.
- [x] Сохранить -race -count=1 для всех пакетов; Sandbox/SafeFS вынесен в отдельный обязательный job.
- [ ] Сравнить Go tests 1/2 shards; включить matrix только при измеримом выигрыше.
- [x] Проверять отсутствие пропущенных, дублирующихся и пустых shards; gate сверяет полный inventory и SHA.

Результаты первого контролируемого измерительного workflow на одном commit SHA:

| Конфигурация | Race wall-clock | Runner-minutes | Самый долгий job | Разброс |
|---|---:|---:|---:|---:|
| 2 shards | 439 с | 12,47 | 439 с | 130 с |
| 3 shards | 232 с | 11,03 | 232 с | 27 с |
| 4 shards | 310 с | 14,62 | 310 с | 165 с |

Выбраны 3 shards: лучший wall-clock и runner-minutes среди проверенных вариантов. У 2/4 shards наблюдалась аномально долгая установка FFmpeg; это учтено как setup variance. Максимальная команда \`go test\` при трёх shards — 201,801 с против 352,074 с в нешардированном Race job. Один измерительный запуск не заменяет требование пяти сопоставимых контрольных запусков.

Экспериментальный workflow изолирован от обычного PR CI: запускается вручную через `workflow_dispatch` либо при изменении файла измеренных весов. Изменения runner/тестов и обычные изменения PR не запускают матрицу 2/3/4.

Коммит: ci: shard Go race tests by measured package duration.

### 5. Playwright sharding

- [x] Проверить Playwright config, fixtures, порты и параллельную изоляцию в отдельном workflow.
- [x] Сравнить 1/2 shards на одном SHA; сохранить trace и screenshots при ошибке.
- [x] Объединить blob reports и сверить полный discovery с результатами.
- [ ] Включать 2 shards в обязательный CI только при подтверждённом выигрыше; общий gate должен требовать 0 FAIL, 0 SKIP, 0 FLAKY и блокировать отсутствие любого shard.

Изолированный запуск [#48742706013](https://github.com/kex1tu/music_service/actions/runs/48742706013) на `4742c23` подтвердил 104/104 теста в обоих вариантах, без пропусков, повторных попыток и ошибок. Один shard: 131 с job wall-clock и 131 runner-секунда; два shards: 121 с от первого старта до завершения последнего и 227 runner-секунд. Выигрыш 10 с при дополнительных 96 runner-секундах не сокращает наблюдаемый критический путь `build → legacy → gate`; Playwright остаётся одним job. Первый эксперимент [#48741616887](https://github.com/kex1tu/music_service/actions/runs/48741616887) завершился ошибкой: тест audit удерживал только первый из двух одновременных запросов, поэтому второй снимал индикатор загрузки. Фикстура исправлена; пять локальных повторов прошли, а повторный эксперимент на новом SHA полностью зелёный. Экспериментальный compare job блокируется при падении shard и проверяет точный inventory, SHA и checksum blob reports.

Коммит: ci: shard Playwright and merge execution reports.

### 6. Окружение и кеширование

- [ ] Устанавливать Go, Node/pnpm, FFmpeg, Chrome и CI-инструменты только в нужных jobs.
- [ ] Оптимизировать Go build/module cache, pnpm store и browser cache; версии и lockfiles остаются закреплёнными.
- [ ] Измерять холодный и прогретый кеш, runner-minutes и повторную компиляцию.
- [ ] Не кешировать успешные результаты тестов вместо выполнения проверок.

Очередность оставшихся работ после согласования 11.12.2026: проверить и опубликовать изолированный Playwright experiment; проверить Browser и Production build без FFmpeg; ускорить Legacy duplicates; повторно измерить критический путь; внедрить Playwright sharding только при подтверждённом выигрыше; провести окончательную full-приёмку после интеграции KEX-15.

Проверка FFmpeg: Browser выполнил 104 Playwright теста, а Production build прошёл typecheck, lint, Vitest, Vite, проверки встроенных ресурсов и Go build при подставленных локальных `ffmpeg`/`ffprobe`, завершающихся ошибкой. CI [#48742716151](https://github.com/kex1tu/music_service/actions/runs/48742716151) подтвердил обе группы без установки FFmpeg и итоговый gate, 12/12 SUCCESS. Legacy duplicates использует три небольших синтетических MP3, проверяет их SHA-256 перед копированием во временную медиатеку и по-прежнему проверяет отказ для разных записей, слияние одинаковых и перенос LRC. Локальный реальный UI сценарий прошёл при недоступном FFmpeg; CI [#48743661138](https://github.com/kex1tu/music_service/actions/runs/48743661138) подтвердил Legacy и gate, 12/12 SUCCESS. Кандидат бинарника по-прежнему скачивается из Build и сверяется по commit SHA и SHA-256 до запуска Legacy.

Повторное измерение baseline CI (разные SHA, runner и состояние кеша; не контрольная серия full):

| Run / SHA | Workflow | Active wall-clock | Runner time | Build | Legacy | Browser | Самый долгий Race shard |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| [#48741623660](https://github.com/kex1tu/music_service/actions/runs/48741623660) / `7c378c3` | 332 с | 329 с | 1262 с | 110 с | 48 с | 139 с | 294 с |
| [#48742716151](https://github.com/kex1tu/music_service/actions/runs/48742716151) / `4742c23` | 360 с | 356 с | 1296 с | 96 с | 104 с | 108 с | 315 с |
| [#48743661138](https://github.com/kex1tu/music_service/actions/runs/48743661138) / `844f07d` | 352 с | 348 с | 1279 с | 92 с | 32 с | 99 с | 309 с |

На последнем запуске критический путь проходит через Race shard 0 и gate. Ускорение Legacy job на последнем запуске относительно предыдущего составило 72 с, но workflow занял 352 с из-за Race shard 0. Цель ≤5 минут пока не достигнута. Playwright sharding остаётся только экспериментом: измеренный выигрыш 10 с при +96 runner-секундах не улучшил бы этот критический путь. Следующее измерение на одинаковом SHA и окончательная full-приёмка остаются после интеграции KEX-15.

Коммит: perf(ci): optimize runner setup and dependency caching.

### 7. Итоговый gate и совместимость

- [ ] Gate агрегирует каждый обязательный job/shard через always() и проверяет итоговые conclusion, отсутствие skipped/missing и полноту artifacts.
- [ ] Добавить негативные тесты на FAIL, CANCELLED, SKIPPED, missing job, missing shard, повреждённый report и неверный SHA.
- [ ] Сохранить KEX-33 outputs, checksum и deploy-only-from-main контракт.
- [ ] Проверить concurrency независимых PR, отмену устаревших запусков и отсутствие deploy на PR/push/manual CI.
- [ ] Сверить required checks read-only; branch protection/rulesets не менять без отдельного согласования.

Коммит: ci: enforce complete verification through aggregate gate.

### 8. Бенчмарк, документация и ревью

- [ ] Выполнить локальный verify.sh full на актуальной интегрированной базе, полный Go tests, полный Go Race, все Playwright shards, axe, Vitest, API types, OpenAPI, Doccheck, Sandbox/SafeFS и production build.
- [ ] Выполнить минимум 5 сопоставимых полных запусков на одинаковом SHA; записать неуспешные попытки, cache state, runner и причины.
- [ ] Сравнить mean/median/P95 wall-clock, каждый job, очередь, суммарные runner-minutes, количество пакетов и тестов.
- [ ] Подготовить PR в develop с архитектурой, схемой jobs, таблицей до/после, контрольными запусками, инструкцией диагностики shard и доказательством сохранения gates.
- [ ] Провести независимое read-only ревью; закрыть замечания до запроса merge.

Коммит: docs(ci): document parallel verification and benchmark results.

## Критерии приёмки

- Полный набор прежних обязательных проверок сохранён; все 13 этапов имеют подтверждённые эквиваленты.
- 100% Go package inventory выполняется в обычном и race suite; нет дубликатов, пропусков и пустых shards.
- Playwright discovery полностью покрыт; 0 FAIL, 0 SKIP, 0 FLAKY.
- CI gate не может выдать PASS при failure, cancellation, skip или отсутствии обязательного результата.
- Локальный verify.sh full остаётся достоверным способом полного подтверждения качества.
- Проверенный артефакт привязан к commit SHA и SHA256; deploy workflow и production не затронуты.
- Пять сопоставимых успешных контрольных запусков опубликованы; целевой median full CI ≤5 минут. Если недостижимо, зафиксировать измеренные причины, не ослабляя критерии.
- Независимое ревью завершено. Merge и deploy остаются отдельными разрешениями.

## Риски и откат

Главные риски: дисбаланс длительности пакетов, повторная компиляция Go на нескольких runners, общие fixtures/порты Playwright, неполная агрегация matrix outputs, отличия baseline/full и ложный cache hit. Митигация — точный inventory, тесты агрегатора, сохранение исходных suites и сравнение runner-minutes.

До merge откат — исправить или закрыть PR. После merge — отдельный revert PR с восстановлением прежнего workflow и required status checks. Не менять branch protection и не выполнять production deploy в рамках KEX-35.

## Интеграция с KEX-15

Разработка KEX-35 изолирована и может идти параллельно. Не изменять PR #63 и его ветку. После интеграции KEX-15 в develop обновить базу рабочей ветки, разрешить конфликты verify.sh/verify.yml только после проверки полного diff и повторно выполнить full CI на объединённом состоянии. После интеграции KEX-35 в develop повторно подтвердить актуальный полный CI для KEX-15, если её PR ещё открыт. KEX-16 не менять.
