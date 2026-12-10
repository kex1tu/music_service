# KEX-15 — план комплексной приёмки React frontend

Статус: **утверждён владельцем 2026-12-09, в работе**. Уровень: **L** вместо M в [Linear KEX-15](https://linear.app/kex1tu/issue/KEX-15): новая dev-зависимость, изменение обязательного CI и проверка файловой безопасности. База анализа: `origin/develop` `14f0b3e9f8f5d3381aab3354569e57262077435e` от 2026-12-09. KEX-14 более не блокирует задачу; KEX-15 блокирует KEX-16.

Корректировка владельца от 2026-12-09: визуальные эталоны, snapshot-тесты и `toHaveScreenshot` исключены. Скриншоты нужны только для диагностики и ручной визуальной приёмки. Автоматическая адаптивность на 11 ширинах остаётся обязательной.

## Источники и границы

- [Критерии этапа #13](acceptance-criteria.md), [матрица эквивалентности](equivalence-matrix.md), [функциональные спецификации](functional-specs.md), [решения MVP](decisions.md), [план миграции](migration-plan.md).
- [Матрица проверок](../../development/testing.md), [runner](../../../scripts/verify.sh), [CI](../../../.github/workflows/ci.yml), [reusable verification](../../../.github/workflows/verify.yml).
- Требования: [MOB-04](../../requirements/interface.md#mob-04--визуальная-проверка), [SEC-03](../../requirements/constraints.md#sec-03--аутентификация-и-сессия), [API-01](../../requirements/constraints.md#api-01--публичный-http-контракт); функциональные ID берутся из строк `FR-*` матрицы, сами `FR-*` не являются новыми требованиями.
- Первое и повторное ревью [KEX-13: 1](https://github.com/kex1tu/music_service/pull/61#issuecomment-7523891495), [KEX-13: 2](https://github.com/kex1tu/music_service/pull/61#issuecomment-7525608599), [KEX-14: 1](https://github.com/kex1tu/music_service/pull/62#issuecomment-7546589718), [KEX-14: 2](https://github.com/kex1tu/music_service/pull/62#issuecomment-7548366970). Их выводы относятся к прежним ревизиям: каждое замечание перепроверяется на текущем HEAD тестом и кодом.
- Область изменений: `frontend/tests/`, профильные `frontend/src/**/*.test.ts(x)`, профильные Go/HTTP/SQLite тесты в `internal/`, `frontend/package.json`, `frontend/pnpm-lock.yaml`, `scripts/verify.sh`, `scripts/test_verify.py`, `.github/workflows/verify.yml` и затронутая документация. Правки production-кода, API, БД и backend-логики при обнаружении дефектов требуют отдельного расширения scope. Маршрут `/`, legacy, deploy и KEX-17 не изменяются.

## Матрица покрытия на старте

«Есть» означает найденный тест или механизм на HEAD, а не положительный результат KEX-15. Перед закрытием строки требуется исполнение и протокол результата. Все 12 критериев Linear остаются открытыми.

| Критерий Linear | Существующее покрытие | Пробел → необходимая проверка |
|---|---|---|
| 1. Vitest | 9 файлов: API client, auth, downloader, SoundCloud, library/radar models, legacy regressions | Проверить query keys, invalidation, polling/backoff, пагинацию, массовые операции, stale responses и повторные действия; добавить только отсутствующие случаи |
| 2. Playwright E2E | 10 файлов: auth, navigation, downloader, SoundCloud, library, audit, radar и компоненты | Сопоставить каждую обязательную строку `FR-*` с исполняемым сценарием; дополнить путь одиночных/массовых тегов, обложек, текстов, выпуска, скрытия/восстановления и ошибок |
| 3. Визуальная и адаптивная приёмка | `navigation.spec.ts` сохраняет диагностические скриншоты 11 ширин; отдельные файлы сохраняют выборочные кадры | Дополнить Playwright-проверки переполнения, обрезания, видимости и доступности действий на 11 ширинах; скриншоты использовать вручную, без эталонов и сравнения |
| 4. WCAG 2.2 AA | Компонентные проверки клавиатуры и фокуса | Нет axe-зависимости и `accessibility.spec.ts`; добавить автоматические правила и ручную матрицу screen reader, контраста, порядка Tab, focus trap/restore, live regions, виртуализации; axe сам по себе не подтверждает WCAG |
| 5. Мобильная адаптивность | 11 ширин в навигации и нескольких разделах | Матрица всех основных разделов, документа и прокручиваемых контейнеров; проверка доступности действий и safe-area без маскировки обрезания |
| 6. Сложные мобильные состояния | Есть узкие состояния библиотеки, аудита, радара и короткий landscape в навигации | Длинные строки, таблица/редактор, вложенные диалоги, крупный шрифт, zoom, landscape, экранная клавиатура и кнопки подтверждения; реальные OS-свойства отметить как ручную проверку |
| 7. Ошибки | API client и отдельные 401/4xx/5xx/network UI-тесты | Матрица 401/404/409/500, timeout, пустой ответ, retry, stale result и частичный успех для каждого критического сценария |
| 8. Восстановление | Есть reload в auth, shell, radar и части очереди | Проверить возврат между разделами, черновики, фильтры, повторное чтение с сервера и защиту от устаревшего ответа |
| 9. Фоновые задачи | Audit/radar/downloader polling в Playwright/Vitest | Проверить backoff, terminal stop, reload/re-entry, запуск другим клиентом и потерю ответа, включая серверные инварианты Go/HTTP |
| 10. Фокус | `components.spec.ts`, skip link | Проверить последовательность Tab, trap/restore для всех основных диалогов, вложенные меню, уведомления и виртуализированную таблицу |
| 11. Массовые операции | Базовые audit/tag/download сценарии | Проверить partial failure, повторное/конкурентное нажатие, состояние после reload и сохранность незатронутых файлов в реальных изолированных Go/HTTP тестах |
| 12. Безопасное редактирование | UI подтверждает часть destructive действий; имеются Go тесты organizer, sandbox, scanner | Подтверждение всех опасных действий плюс реальные тесты PathSandbox, транзакций MP3/sidecar, stale versions и совместного доступа; мокированный Playwright недостаточен |

## Порядок реализации после утверждения

1. Создать трассировку `FR-* → сценарий legacy → React/UI → тест → результат` для обязательного MVP; отдельно записать отложенные плеер, глобальный поиск и торрент, решение для KEX-16. Не расширять MVP. Снять исходное число тестов по фактическому `--list` и Vitest.
2. По каждому замечанию двух ревью составить таблицу `ID | актуальный код | тест | PASS/FAIL/PARTIAL/NOT VERIFIED | остаточный риск`. Сначала воспроизвести подозрительные P1 на синтетической медиатеке, временной SQLite и замоканных провайдерах. Оценивать начальные P1/P2 и новые N-P1/N-P2 KEX-13; начальные P1/P2, остатки R1/R2 и новые N1–N4 KEX-14. Наличие исправляющего коммита без теста не даёт PASS.
3. Дополнить Vitest и Playwright только после инвентаризации, используя действующие фикстуры и helpers. На всех 11 ширинах проверить геометрию документа и контейнеров, доступность содержимого, кнопок, диалогов и мобильных состояний. Скриншоты сохранять только как диагностические артефакты и для ручной приёмки, без эталонов в Git. Проверить реальные browser flows в изолированном окружении. Для системной клавиатуры, safe-area устройства и screen reader провести ручную проверку при наличии устройства; иначе указать NOT VERIFIED.
4. Добавить `@axe-core/playwright` только в `devDependencies` штатным `pnpm add -D`, зафиксировать lockfile. Правила WCAG 2.2 AA запускать для основных страниц, форм, диалогов и интерактивных состояний; каждый exception обосновывать адресно. Node/pnpm остаются только на стадии dev/test/build.
5. Сохранить структуру `verify.sh`: потребовать audit/radar/accessibility тесты и зависимость, доказать запуск полного набора Playwright без фильтра и отсутствие silent skip/`test.only`. Добавить регрессии runner на отсутствие файла/зависимости, упавший accessibility тест и передачу ошибок. После успешного локального `full` переключить `.github/workflows/verify.yml` с `baseline` на `full`, сохранив Go suite/race, Sandbox/SafeFS race, Gitleaks, Doccheck, OpenAPI diff, production build, Playwright и legacy regressions. Reusable `verify.yml` вызывается и ручным deploy workflow, поэтому перед изменением проверить его входы, условия и ожидаемую длительность; механизм deploy не менять и не запускать.
6. После каждого логического блока — профильные тесты и review diff. Итог: `bash scripts/verify.sh full --base origin/develop`, тесты скрипта, actionlint, `git diff --check`, проверка PR CI на последнем HEAD. Runner уже включает typecheck, ESLint, Vitest, Go tests/vet/race, doccheck, API types, Playwright, Gitleaks и production build; отдельно запускать только не охваченные им проверки. Не отмечать критерий без результата.

## Совместимость, риски, откат

- Новая зависимость используется только в тестах; lockfile фиксирует версию. Альтернатива — ручные проверки a11y, но она не обеспечивает повторяемый CI; чистый axe без ручной проверки также недостаточен.
- `full` увеличит время и может выявить настоящие дефекты или нестабильные тесты. Переход на `full` затронет и проверку перед ручным deploy через общий reusable workflow; лимит времени и контракт артефакта нужно проверить. CI переключается только после локальной проверки; нельзя ослаблять правила, допуски изображений или заменять обязательные проверки. Откат CI — вернуть предыдущий вызов `baseline` отдельным проверенным коммитом; тесты и lockfile можно отменить обычным revert без изменения production-артефакта. Разделение CI/deploy и ручной деплой сохраняются.
- Ручные скриншоты зависят от шрифтов и браузерной версии; при визуальной приёмке записывать окружение. Автоматические тесты проверяют геометрию и доступность, но не оценивают эстетику Soft Black; отдельная ручная приёмка остаётся обязательной.
- Старые ревью указывают на возможную потерю MP3/sidecar, неверную дедупликацию и конкурентные worker. Если текущий HEAD воспроизводит такой дефект, зафиксировать точный тест и риск, остановить зависимую часть и согласовать расширение scope либо отдельное решение владельца. Тесты не должны обращаться к настоящей медиатеке или production БД.
- KEX-16 нельзя объявлять готовой при FAIL, обязательном NOT VERIFIED или неразрешённом блокирующем замечании. Для уровня L до merge требуется независимое ревью; собственная самопроверка его не заменяет. Push и PR в `develop` разрешены владельцем после проверок; merge/deploy отдельно не выполняются.

## Результат автоматических проверок 2026-12-09

`bash scripts/verify.sh full --base origin/develop`: **13 PASS, 0 FAIL/BLOCK** на рабочем дереве до переключения CI; включая Go suite/race, production build, Vitest, typecheck, lint, OpenAPI, полный Playwright и legacy browser. `scripts/test_verify.py`: 23 PASS; `scripts/test_ci_base.py`: 10 PASS; `actionlint`, `bash -n`, `git diff --check`: PASS. Браузер локально: Chrome for Testing 159.0.8154.6, версия из установленного Playwright. CI на опубликованном HEAD проверяется отдельно после push. Скриншоты `navigation.spec.ts` остаются только временными диагностическими артефактами теста.

### Матрица критериев KEX-15

| № | Состояние | Доказательство и ограничение |
|---|---|---|
| 1 Vitest | PASS | Полный `frontend test` внутри production build |
| 2 Playwright E2E | PARTIAL | Полный browser suite прошёл для загрузок, тегов, аудита и радара; исчерпывающая ручная сверка каждой строки `FR-*` ещё нужна |
| 3 Визуальная и адаптивная приёмка | PARTIAL | 11 ширин в `navigation.spec.ts`, `components.spec.ts`, audit/radar; независимое ревью обнаружило неполную геометрию реальных действий и риск скрытого clipping; ручная оценка внешнего вида NOT VERIFIED |
| 4 WCAG 2.2 AA | PARTIAL | axe на шести разделах и диалоге PASS; ручной screen reader, контраст в реальных настройках и порядок обхода всех состояний NOT VERIFIED |
| 5 Мобильная адаптивность | PARTIAL | 11 ширин, отсутствие горизонтального переполнения в ключевых разделах и диалогах PASS; физические устройства и safe-area NOT VERIFIED |
| 6 Сложные мобильные состояния | PARTIAL | Длинные строки audit/radar, узкие диалоги и короткий landscape проверены; системная клавиатура, zoom и крупный шрифт на устройстве NOT VERIFIED |
| 7 Ошибки | PARTIAL | Существующие UI/API тесты покрывают сетевые и серверные ошибки, stale и retry; полной матрицы ошибок каждого сценария нет |
| 8 Восстановление состояния | PARTIAL | Reload/re-entry проверены в auth, очереди, audit/radar; все черновики и фильтры не подтверждены |
| 9 Фоновые задачи | PARTIAL | Go/HTTP и browser тесты polling, отмены и повторного входа прошли; реальный длительный запуск с провайдерами NOT VERIFIED |
| 10 Фокус | PARTIAL | Radix dialog trap/restore, меню, skip link и Tab проходят; ручной screen reader NOT VERIFIED |
| 11 Массовые операции | PARTIAL | Audit/tag/queue тесты и изолированные Go фикстуры проходят; все межмодульные конкурентные сочетания не подтверждены |
| 12 Безопасное редактирование | PARTIAL | Подтверждения и PathSandbox/organizer тесты проходят; пользовательские реальные данные не используются, ручная приёмка не завершена |

### Матрица прежних независимых ревью

PASS означает успешный профильный тест на текущем коде в составе `full`; PARTIAL означает, что конкретная ветвь из замечания ещё не доказана. Старый вердикт REQUEST CHANGES не заменяется этим отчётом и требует нового независимого ревью.

| Ревью / ID | Текущая проверка | Итог |
|---|---|---|
| KEX-13 P1-1 буквальные `%`-пути | `TestAuditLiteralPathsAndPartialFix`, `TestNormalizeNavidromeLibraryPreservesLiteralPercentPath` | PASS для проверенных маршрутов; все файловые операции требуют дальнейшего аудита |
| KEX-13 P1-2 конкурентный жанр | `TestAuditGenreCorrectionPreservesConcurrentEditorChanges` | PASS |
| KEX-13 P1-3 устаревшие теги | `TestAuditRejectsStaleTagProposal` | PASS |
| KEX-13 P1-4 хэш цензуры | `TestCensorshipAudioRejectsReplacedTrack` | PASS |
| KEX-13 P1-5 позиции дозагрузки | `TestVerifiedBackfillQueueRejectsStaleAndConcurrentSelections`, `TestAuditExplicitBackfillRequiresFreshCatalog` | PASS |
| KEX-13 P1-6 фоновое наблюдение | audit browser сценарии scan/re-entry и pending mutation | PARTIAL: все переходы queued/retry при смене категории не проверены |
| KEX-13 P2-1 частичный результат путей | `TestAuditLiteralPathsAndPartialFix`, audit browser partial errors | PASS |
| KEX-13 P2-2 пагинация и safe count | audit browser pagination и global safe count | PASS |
| KEX-13 P2-3 история цензуры | audit browser fixture `previous_decision` | PARTIAL: аудио эталона и реальная повторная оценка не проверены |
| KEX-13 P2-4 жизненный цикл мутации | audit browser pending mutation across navigation | PASS для UI; конкурентный серверный клиент отдельно |
| KEX-13 N-P1-1 pending source | queue persistence/cleanup тесты | PARTIAL: отдельная гонка сохранения source не воспроизведена |
| KEX-13 N-P1-2 READY/retry backfill | queue/backfill тесты | PARTIAL: вся матрица READY и повторов не доказана |
| KEX-13 N-P1-3 Navidrome/cover writer | новый тест буквального Navidrome пути, organizer/audit suite | PARTIAL: одновременная запись обложки не проверена |
| KEX-13 N-P1-4 отмена cover worker | audit stress/race suite | PARTIAL: точный lifecycle после cancel не изолирован |
| KEX-13 N-P2-1 live safe counts | Независимое ревью PR #63: `GetTagIssues` использует классификацию SQLite и отдельно читает актуальные теги только для видимой страницы. Browser global safe count относится к P2-2, а не к N-P2-1 | FAIL: согласованность items/filter/total_count/safe_count после внешнего изменения MP3 не доказана |
| KEX-13 N-P2-2 cover partial/limit | audit browser partial errors, cover suite | PARTIAL: граница 1000 не проверена |
| KEX-13 N-P2-3 catalog version/sidecar | stale catalog и organizer suite | PARTIAL: sidecar в гонке не проверен |
| KEX-13 N-P2-4 API contracts | OpenAPI generation diff и contract tests | PARTIAL: семантическая полнота не доказана |
| KEX-14 P1-1 feed pagination | radar browser pagination и DB feed tests | PASS |
| KEX-14 P1-2 cancel worker | `TestRadarCancelKeepsWorkerActiveUntilTerminal` | PASS |
| KEX-14 P1-3 потерянный ответ | `TestRadarDownloadAtomicReceiptAndReplay`, radar browser lost response | PASS |
| KEX-14 P1-4 stale receipt/job | `TestRadarDownloadSourceChangeAndConfirmedReplay` | PASS |
| KEX-14 P2-1 повторный вход/backoff | radar browser polling/re-entry | PASS для UI |
| KEX-14 P2-2 фильтр A→B→A | radar browser filter return | PASS |
| KEX-14 P2-3 Deezer override | radar browser clear override | PASS |
| KEX-14 R1 single scan admission | `TestRadarSingleScanSharesAdmissionAndCancellation` | PASS |
| KEX-14 R2 смена источника | `TestRadarDownloadSourceChangeAndConfirmedReplay` | PASS |
| KEX-14 N1 radar→ordinary dedup | `TestRadarDownloadSourceChangeAndConfirmedReplay`, batch и terminal retry | PASS для активной задачи; намеренный повтор после terminal сохранён |
| KEX-14 N2 legacy stale feed | `legacy-radar.test.ts` с обратным порядком ответов | PASS |
| KEX-14 N3 восстановление receipt | `TestRadarDownloadSourceChangeAndConfirmedReplay`, явный confirmed retry | PASS для подтверждённого повтора; ручной UX отдельно |
| KEX-14 N4 merge receipt | `TestRadarMergePreservesBothDownloadReceipts`, `TestRadarDownloadMergedReceiptDoesNotCreateAnotherJob` | PASS |

## Доработка после независимого ревью PR #63 (2026-12-10)

Владелец утвердил выполнение L-плана исправлений в существующей ветке `test/KEX-15-frontend-acceptance`, один коммит — одно логическое изменение. Scope расширен только на необходимые исправления P1/P2 в production-коде и контрактные изменения, если без них невозможно устранить подтверждённый дефект. Без переключения frontend, удаления legacy, изменения архитектуры, merge или production-деплоя.

Ревью HEAD `22813e34`: REQUEST CHANGES; по отчёту 21 PASS, 9 PARTIAL, 1 FAIL из 31 прежнего замечания. Эти цифры относятся к ревью, а не к результату новых коммитов. Неполные проверки не засчитываются как PASS.

| Блок | Следующая работа | Состояние |
|---|---|---|
| N-P2-1 | Согласованный снимок тегов, фильтров и глобальных счётчиков; regression после внешнего редактирования MP3; не вводить неконтролируемое чтение всей медиатеки при каждом запросе | FAIL, реализация не завершена |
| P1-1, P1-6, P2-3 | LiteralPath для остальных затронутых файловых операций, lifecycle polling, реальная повторная оценка цензуры | PARTIAL |
| N-P1-1…N-P1-4 | Детерминированные гонки source move/reservation, READY/retry/cleanup, Navidrome/cover writer, cancel/restart worker с блокирующим provider | PARTIAL |
| N-P2-2…N-P2-4 | 1001 альбом, partial sidecar errors, конкурентная публикация cover, семантика runtime/OpenAPI | PARTIAL |
| WCAG 2.2 AA | Содержательные интерактивные состояния, ошибки, live regions, фокус, screen reader и контраст | PARTIAL |
| Адаптивность | 11 ширин, clipping и видимые/доступные действия, вложенные диалоги, цензура, крупный шрифт и zoom | PARTIAL |
| Silent skip | Реальный JSON-отчёт Playwright, fail при skipped/empty/invalid, passed/failed/skipped/flaky в CI, сохранение исходного exit code | Код и автономные тесты опубликованы в `756a57e`; полный CI не подтверждён на момент записи |
| FR-трассировка, ошибки и восстановление | Дополнить доказательства 12 критериев и прежних регрессий, не переписывая KEX-14 | PARTIAL |
| Ручная приёмка | Физические устройства, safe-area, системная клавиатура, screen reader и контраст | NOT VERIFIED |

Профильная проверка коммита `756a57e`: `bash -n scripts/verify.sh`, `git diff --check` и 31/31 автономных тестов `scripts/test_verify.py` прошли в изолированной копии двух исходных файлов, сверенных по blob SHA. Это не полный checkout и не реальный запуск Playwright. Полный `verify.sh full`, Go suite/race, production build, браузер и Doccheck подлежат проверке в репозитории. Результат исходного full-прогона от 2026-12-09 не переносится на новый HEAD.

До новой независимой приёмки KEX-15 не считать завершённой, KEX-16 не начинать.


### Продолжение исправлений — 2026-12-10

CI [48524146082](https://github.com/kex1tu/music_service/actions/runs/48524146082) завершился SUCCESS на `d47e111`, включая защиту runner от silent skip. Это исторический результат, не подтверждение последующих изменений.

| Коммит | Изменение и доказательство, ожидающее CI |
|---|---|
| `aa4da01` | N-P2-1: live ID3 snapshot, одинаковая классификация списка и сводки, фильтры и счётчики до limit; Go/HTTP регрессия изменения файла без rescan, восстановления mtime и удаления |
| `2d37c0d` | N-P1-4: `TestBatchCoversCancelKeepsWorkerReservedUntilExit`, блокируемый mock provider, отмена и повторный запуск после фактического выхода |
| `6e90f6b` | N-P2-2: `TestBatchCoversSelectsAll1001MissingAlbums`, `TestBatchCoversReportsSidecarWriteFailure`; реальная временная SQLite и частичный результат при конфликте sidecar |
| `4110d7e` | Axe на заполненных состояниях, HTTP-ошибках, аудио и диалогах радара; имя progressbar и восстановление фокуса |
| `4d45f42` | Геометрия элементов до прокрутки, clipping по viewport/контейнерам и trial-click в audit (включая цензуру), radar и library на 11 ширинах |

Матрица выше сохраняет исторические результаты ревью. N-P2-1 исправление опубликовано, регрессия ожидает CI; N-P1-4 и N-P2-2 дополнены тестами, но PASS не присваивается до прогона. N-P1-1…3, N-P2-3…4, остальные неполные сценарии, полная трассировка FR, zoom/крупный шрифт и ручная приёмка остаются открыты. Проверка 1001 альбома подтверждает объём выборки и total worker, а не 1001 реальный вызов провайдера.

Кэш live ID3 не меняет схему SQLite/формат API: проверяет состояние файла, инвалидирует метаданные при изменении, ограничивает тяжёлое чтение видимыми строками; cold-cache чтение метаданных и stat по индексированным путям остаются. Это не атомарный снимок всей файловой системы при одновременной внешней записи. Проверку версии перед записью не ослабляли.

Локально Go 1.26 и pnpm/Playwright недоступны, сетевой доступ к зависимостям заблокирован; Go-файлы проверены gofmt и сверены по blob SHA, но реальные тесты новых коммитов выполняются только CI. Статусы критериев сохраняются PARTIAL/NOT VERIFIED до фактических доказательств. Без merge, deploy, KEX-16.

## Сверка после `f764cab` и продолжение L-плана — 2026-12-10

Последний подтверждённый зелёный baseline: [CI #48553935488](https://github.com/kex1tu/music_service/actions/runs/48553935488), HEAD `f764cab75683e04ef235b64393234e09d1f79169`, develop `14f0b3e9f8f5d3381aab3354569e57262077435e`. Журнал: 13/13 gates PASS, Playwright 124 PASS, 0 FAIL/SKIP/FLAKY. Это доказательство для baseline, а не для новых коммитов. Новые запуски на промежуточных HEAD отменены concurrency; полный CI на новом HEAD требуется. Локальный checkout не состоялся (DNS github.com), Go 1.26 и pnpm не доступны; новых локальных тестов не запускали.

| Коммит | Добавленное доказательство (ещё не подтверждено исполнением) |
|---|---|
| `3e71812` | `TestBackfillReservationRejectsInFlightScannerSourceMove`: реальный scanner/organizer move, барьер после переноса до reconcile, source_path вне target; запрет admission и восстановление после завершения |
| `6608705` | `TestBackfillReservationThroughReadyRetryAndCleanup`: READY/PARTIAL_READY, MP3/LRC staging, failure SQLite при публикации retry, сохранение reservation, повтор cleanup. Импорт моделируется обновлением каталога, не реальным importer |
| `fdfda76` | `TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes`: два порядка отложенного writer, третий редактор, ID3/APIC/audio/LRC/sidecar/индекс |
| `877fd00` | `TestCatalogCoverRejectsStaleBeforeAndDuringDownload`, `TestCatalogCoverConcurrentPublicationKeepsExistingSidecar`, `TestCatalogCoverRejectsInvalidOrOversizedResponsesBeforeMutation`. Валидация декодируемого JPEG/PNG до изменения тегов: некорректный ответ мог удалить старый APIC. Дополнительная проверка оптимизации до записи; архитектура/схема не меняются |
| `952da20` | `TestContract_AuditVersionedWritesAndPartialAliases`, `legacy-audit.test.ts`: обязательные версии, три alias-группы, HTTP 409/400, required batch response fields, partial legacy toast. Не исчерпывающий валидатор OpenAPI |
| `a7756fb` | `TestBackfillCoverUsesLiteralPercentAlbumAndTrackPaths`: %25/%2F/%2e, защита декодированного соседа |
| `a5d84d9` | `TestCensorshipReevaluationKeepsDecisionHistoricalAndStreamsReference`: реальные synthetic MP3/ffmpeg, повторный запуск, previous_decision, обязательные хэши, точные HTTP Range bytes для target/reference, MP3/LRC неизменны |
| `d6659b2` | `audit.spec.ts`: queued/running/paused/cancel/retry, reload, смена категории, отказ от отмены и подтверждение, status live region; mock HTTP |
| `3476f74` | `downloader.spec.ts`: заполненный Pre-Flight, 640/320 CSS px как приближение reflow при zoom 200/400%, 200% resolved text, 390×420, clipping/actionability/axe/focus. Не реальный системный zoom или экранная клавиатура |

### Матрица 31 замечания — состояние доказательств

PASS (baseline) = конкретное ранее указанное доказательство входит в зелёный full на f764cab, а не независимый вердикт о новом HEAD. PARTIAL = остаётся пробел либо новый тест ещё не исполнялся. Матрица не заменяет повторное независимое ревью. Исторический REQUEST CHANGES сохранён выше.

| ID | Доказательство | Состояние / остаток |
|---|---|---|
| KEX-13 P1-1 | TestAuditLiteralPathsAndPartialFix, TestNormalizeNavidromeLibraryPreservesLiteralPercentPath, TestContract_LyricsLiteralPaths; a7756fb | PARTIAL: новый cover тест ожидает CI; прочие операции не исчерпаны |
| KEX-13 P1-2 | TestAuditGenreCorrectionPreservesConcurrentEditorChanges | PASS (baseline) |
| KEX-13 P1-3 | TestAuditRejectsStaleTagProposal | PASS (baseline) |
| KEX-13 P1-4 | TestCensorshipAudioRejectsReplacedTrack | PASS (baseline) |
| KEX-13 P1-5 | TestVerifiedBackfillQueueRejectsStaleAndConcurrentSelections, TestAuditExplicitBackfillRequiresFreshCatalog | PASS (baseline) |
| KEX-13 P1-6 | audit.spec.ts polling/re-entry; d6659b2 | PARTIAL: новый lifecycle ожидает CI, все worker состояния не исчерпаны |
| KEX-13 P2-1 | TestAuditLiteralPathsAndPartialFix; audit paths partial errors | PASS (baseline) |
| KEX-13 P2-2 | audit pagination, global safe count | PASS (baseline) |
| KEX-13 P2-3 | TestCensorshipAudioRejectsReplacedTrack; audit browser evidence; a5d84d9 | PARTIAL: новый rerun/range ожидает CI |
| KEX-13 P2-4 | audit pending mutation across navigation | PASS (baseline, UI) |
| KEX-13 N-P1-1 | TestBackfillReservationRejectsInFlightScannerSourceMove | PARTIAL: CI не подтверждён |
| KEX-13 N-P1-2 | TestBackfillReservationThroughReadyRetryAndCleanup | PARTIAL: CI, реальный importer не пройден |
| KEX-13 N-P1-3 | TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes | PARTIAL: CI, все sidecar interleavings не исчерпаны |
| KEX-13 N-P1-4 | TestBatchCoversCancelKeepsWorkerReservedUntilExit (2d37c0d) | PASS (baseline, worker) |
| KEX-13 N-P2-1 | TestAuditTagIssuesLiveSnapshotAfterExternalEdit (aa4da01) | PASS (baseline, прежний FAIL исправлен для проверенного сценария) |
| KEX-13 N-P2-2 | TestBatchCoversSelectsAll1001MissingAlbums, TestBatchCoversReportsSidecarWriteFailure | PASS (baseline, выборка/partial, не 1001 вызов provider) |
| KEX-13 N-P2-3 | три TestCatalogCover* (877fd00) | PARTIAL: новый CI; все sidecar interleavings не доказаны |
| KEX-13 N-P2-4 | TestContract_AuditVersionedWritesAndPartialAliases, legacy-audit.test.ts, a5d84d9 | PARTIAL: CI, все runtime/OpenAPI conditional semantics и aliases не исчерпаны |
| KEX-14 P1-1 | radar.spec.ts pagination, DB feed | PASS (baseline) |
| KEX-14 P1-2 | TestRadarCancelKeepsWorkerActiveUntilTerminal | PASS (baseline) |
| KEX-14 P1-3 | TestRadarDownloadAtomicReceiptAndReplay, browser lost response | PASS (baseline) |
| KEX-14 P1-4 | TestRadarDownloadSourceChangeAndConfirmedReplay | PASS (baseline) |
| KEX-14 P2-1 | radar browser polling/re-entry | PASS (baseline, UI) |
| KEX-14 P2-2 | radar browser filter return | PASS (baseline) |
| KEX-14 P2-3 | radar browser clear override | PASS (baseline) |
| KEX-14 R1 | TestRadarSingleScanSharesAdmissionAndCancellation | PASS (baseline) |
| KEX-14 R2 | TestRadarDownloadSourceChangeAndConfirmedReplay | PASS (baseline) |
| KEX-14 N1 | TestRadarDownloadSourceChangeAndConfirmedReplay; terminal retry | PASS (baseline, active dedup / intentional retry) |
| KEX-14 N2 | legacy-radar.test.ts | PASS (baseline) |
| KEX-14 N3 | TestRadarDownloadSourceChangeAndConfirmedReplay | PASS (baseline, confirmed retry) |
| KEX-14 N4 | TestRadarMergePreservesBothDownloadReceipts, TestRadarDownloadMergedReceiptDoesNotCreateAnotherJob | PASS (baseline) |

### Матрица 12 критериев — состояние доказательств

| № | Состояние | Доказательство / остаток |
|---|---|---|
| 1 Vitest | PASS (baseline) | full, включая модульные тесты; новый legacy-audit ожидает CI |
| 2 Playwright | PARTIAL | 124/124 baseline; FR-трассировка неполна, новые сценарии ожидают CI |
| 3 Адаптивность | PARTIAL | navigation/components/audit/radar/library: 11 ширин, clipping и actionability на baseline; ручная визуальная оценка NOT VERIFIED |
| 4 WCAG AA | PARTIAL | axe заполненных состояний, ошибок, диалогов, primary disabled/enabled/hover (f764cab) baseline; screen reader NOT VERIFIED |
| 5 Мобильная адаптивность | PARTIAL | 11 ширин и short landscape baseline; устройство/safe-area NOT VERIFIED |
| 6 Сложные мобильные состояния | PARTIAL | 3476f74 — reflow и 200% text ожидают CI; вложенные сценарии и системный zoom/keyboard NOT VERIFIED |
| 7 Ошибки | PARTIAL | audit HTTP 500/recovery, partial batch, auth 401; 952da20 runtime aliases и новые сценарии ожидают CI; полный охват 404/500/network не доказан |
| 8 Восстановление | PARTIAL | library failed draft, radar filter return, audit reload; d6659b2 ожидает CI; все черновики/фильтры после reload не доказаны |
| 9 Фоновые задачи | PARTIAL | cover worker cancel/restart, audit progress backoff, radar worker baseline; d6659b2 lifecycle ожидает CI, остальные переходы не исчерпаны |
| 10 Фокус | PARTIAL | keyboard skip, trap/restore, radar/audit dialogs baseline; 3476f74 ожидает CI; вложенные редакторы и screen reader NOT VERIFIED |
| 11 Массовые операции | PARTIAL | audit partial cover/errors, 1001 выборка baseline; 6608705/fdfda76/952da20 ожидают CI |
| 12 Безопасность файлов | PARTIAL | sandbox/race и подтверждения baseline; новые literal/concurrency/cover regressions ожидают CI; полный RC не доказан |

### Дополнение FR-трассировки (не изменяет исходные критерии)

| FR ID | Доказательство | Ограничение |
|---|---|---|
| FR-DL-02 | downloader.spec.ts preflight selection; 3476f74 | reflow/200% text ожидают CI |
| FR-DL-07, FR-DL-08 | downloader.spec.ts queue controls; queue Go suite | полный worker lifecycle не исчерпан |
| FR-DL-09, FR-AUD-03 | TestBackfillReservationThroughReadyRetryAndCleanup, TestBackfillReservationRejectsInFlightScannerSourceMove | новые тесты pending; настоящий importer не проверен новым тестом |
| FR-AUD-01 | TestAuditTagIssuesLiveSnapshotAfterExternalEdit, audit eight metrics | baseline, не все внешние мутации атомарны |
| FR-AUD-02, FR-LIB-02, FR-AUD-NAVI-01 | genre concurrent tests, TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes, TestContract_AuditVersionedWritesAndPartialAliases | новые тесты pending |
| FR-AUD-04 | audit evidence browser, TestCensorshipReevaluationKeepsDecisionHistoricalAndStreamsReference, d6659b2 | новый backend synthetic MP3 и mock UI pending |
| FR-AUD-COV-01, FR-LIB-06 | covers 1001/partial/cancel, TestCatalogCover*, TestBackfillCoverUsesLiteralPercentAlbumAndTrackPaths | новые тесты pending, не все interleavings |
| FR-AUD-LYR-01, FR-LIB-07 | TestContract_LyricsLiteralPaths, audit lyrics polling, library separate draft | baseline; остальная матрица требует отдельной сверки |

Не готово к итоговой приёмке или повторному финальному ревью до полного зелёного CI и заполнения пробелов. Не объявлять ручную приёмку выполненной. KEX-15 остаётся In Review; merge, production deploy и KEX-16 не выполнялись.
