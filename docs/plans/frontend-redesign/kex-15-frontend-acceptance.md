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

## Актуальная сверка после `b32b46a` и продолжение L-плана — 2026-12-10

Последний полный подтверждённый baseline: [CI #48570834486](https://github.com/kex1tu/music_service/actions/runs/48570834486), HEAD `b32b46ae3a021c66a84f11364731e3ac1d7b5190`, develop `14f0b3e9f8f5d3381aab3354569e57262077435e`. Журнал merge checkout подтверждает 13/13 gates PASS, Playwright 126 PASS, 0 FAIL/SKIP/FLAKY. Ниже все доказательства до b32b46a подтверждены этим full в соответствующих границах. Это не результат нового HEAD. Промежуточные CI [#48574730932](https://github.com/kex1tu/music_service/actions/runs/48574730932) (c34c68a) и [#48575487165](https://github.com/kex1tu/music_service/actions/runs/48575487165) (683b07d) успели выполнить diff/secrets/Go tests/Go vet PASS и затем отменены concurrency; полного PASS нет. Локальный checkout заблокирован DNS github.com; Go 1.26 и pnpm недоступны. Новые browser/race проверки не объявлять PASS.

| Коммит | Добавленное доказательство (PASS в рамках b32b46a, новые коммиты отмечены отдельно) |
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

| `c34c68a` | `internal/features/downloader/backfill_real_import_test.go::TestBackfillReservationThroughRealImport`: READY/PARTIAL_READY, реальный organizer и scanner, MP3/LRC, частичный отказ, retry/cleanup, SQLite DELETE trigger, сохранение reservation, index/catalog, повторная постановка оставшейся позиции. Go tests PASS в промежуточных CI; race/full не подтверждены. |
| `683b07d`, `b042908` | `frontend/tests/library.spec.ts`: late tag save acknowledges only the submitted draft and reload reads saved tags; late lyrics save and search cannot overwrite a newer draft; library tag draft survives 404/409/500/network and explicit retry writes once. Устранена потеря более нового черновика и поздняя подмена текста; 6 новых Playwright cases, исполнение не подтверждено. |
| `bf15e26` | `internal/services/organizer/organizer_test.go::TestMoveAlbumIntoLiteralEditionAndTrackPaths`: буквальный target, локальный и staged MP3, соседние декодированные и staging identities, LRC. Исправлено повторное декодирование selected edition/generated path и неоднозначный источник при backfill. Новый Go/full не подтверждён. |
| `24738a4` | `internal/features/tageditor/batch_edit_test.go::TestBatchEditTags_ConditionalCoverAndPartialAliasContract`: canonical/API alias, обязательный scope, ровно один источник, 400 без изменений MP3, 207 при отказе общей обложки с saved per-track и cover_error. Новый Go/full не подтверждён. |
| `49844a2` | `frontend/tests/library.spec.ts`: populated editor tabs support keyboard reflow, error recovery and preserve lyrics draft. ARIA tab/tabpanel, roving Tab, ArrowLeft/Right/Home/End, 11 ширин, short landscape, 500, axe заполненного состояния. Новый Playwright/full не подтверждён. |

### Матрица 31 замечания — состояние доказательств

PASS (baseline) = конкретное ранее указанное доказательство входит в зелёный full на b32b46a, а не независимый вердикт о новом HEAD. PARTIAL = остаётся пробел либо новый тест ещё не исполнялся. Матрица не заменяет повторное независимое ревью. Исторический REQUEST CHANGES сохранён выше.

| ID | Доказательство | Состояние / остаток |
|---|---|---|
| KEX-13 P1-1 | TestAuditLiteralPathsAndPartialFix, TestNormalizeNavidromeLibraryPreservesLiteralPercentPath, TestContract_LyricsLiteralPaths; a7756fb | PARTIAL: cover literal PASS на b32b46a; bf15e26 новый literal importer NOT VERIFIED, прочие операции не исчерпаны |
| KEX-13 P1-2 | TestAuditGenreCorrectionPreservesConcurrentEditorChanges | PASS (baseline) |
| KEX-13 P1-3 | TestAuditRejectsStaleTagProposal | PASS (baseline) |
| KEX-13 P1-4 | TestCensorshipAudioRejectsReplacedTrack | PASS (baseline) |
| KEX-13 P1-5 | TestVerifiedBackfillQueueRejectsStaleAndConcurrentSelections, TestAuditExplicitBackfillRequiresFreshCatalog | PASS (baseline) |
| KEX-13 P1-6 | audit.spec.ts polling/re-entry; d6659b2 | PARTIAL: lifecycle d6659b2 PASS на b32b46a; все worker состояния не исчерпаны |
| KEX-13 P2-1 | TestAuditLiteralPathsAndPartialFix; audit paths partial errors | PASS (baseline) |
| KEX-13 P2-2 | audit pagination, global safe count | PASS (baseline) |
| KEX-13 P2-3 | TestCensorshipAudioRejectsReplacedTrack; audit browser evidence; a5d84d9 | PASS (baseline, реальная повторная оценка и Range эталона) |
| KEX-13 P2-4 | audit pending mutation across navigation | PASS (baseline, UI) |
| KEX-13 N-P1-1 | TestBackfillReservationRejectsInFlightScannerSourceMove | PARTIAL: scanner source move PASS на b32b46a; другие состояния admission не исчерпаны |
| KEX-13 N-P1-2 | TestBackfillReservationThroughReadyRetryAndCleanup; TestBackfillReservationThroughRealImport (c34c68a) | PARTIAL: моделируемый импорт PASS b32b46a, реальный импорт Go tests PASS #48574730932, полный race/latest HEAD NOT VERIFIED; новые literal destination сценарии не подтверждены |
| KEX-13 N-P1-3 | TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes | PARTIAL: оба порядка MP3 writer PASS b32b46a; все sidecar interleavings не исчерпаны |
| KEX-13 N-P1-4 | TestBatchCoversCancelKeepsWorkerReservedUntilExit (2d37c0d) | PASS (baseline, worker) |
| KEX-13 N-P2-1 | TestAuditTagIssuesLiveSnapshotAfterExternalEdit (aa4da01) | PASS (baseline, прежний FAIL исправлен для проверенного сценария) |
| KEX-13 N-P2-2 | TestBatchCoversSelectsAll1001MissingAlbums, TestBatchCoversReportsSidecarWriteFailure | PASS (baseline, выборка/partial, не 1001 вызов provider) |
| KEX-13 N-P2-3 | три TestCatalogCover* (877fd00) | PARTIAL: три теста PASS b32b46a; все sidecar interleavings не доказаны |
| KEX-13 N-P2-4 | TestContract_AuditVersionedWritesAndPartialAliases, legacy-audit.test.ts (952da20), TestBatchEditTags_ConditionalCoverAndPartialAliasContract (24738a4) | PARTIAL: 952da20 PASS b32b46a, новый alias/conditional test NOT VERIFIED; все runtime/OpenAPI conditional semantics и aliases не исчерпаны |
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
| 1 Vitest | PASS (baseline) | full b32b46a, включая legacy-audit.test.ts; новый HEAD NOT VERIFIED |
| 2 Playwright | PARTIAL | 126/126 b32b46a; 7 новых cases library.spec.ts (683b07d/49844a2) NOT VERIFIED; полный RC не доказан |
| 3 Адаптивность | PARTIAL | navigation/components/audit/radar/library: 11 ширин, clipping/actionability PASS b32b46a; заполненный lyrics (49844a2) NOT VERIFIED; ручная оценка NOT VERIFIED |
| 4 WCAG AA | PARTIAL | accessibility.spec.ts и axe в заполненных audit/radar/preflight PASS b32b46a; editor tab/lyrics axe 49844a2 NOT VERIFIED; screen reader и остаток WCAG NOT VERIFIED |
| 5 Мобильная адаптивность | PARTIAL | 11 ширин и short landscape PASS b32b46a; устройство/safe-area NOT VERIFIED |
| 6 Сложные мобильные состояния | PARTIAL | populated preflight remains operable in zoom-equivalent viewports and enlarged text (3476f74) PASS b32b46a; editor reflow 49844a2 NOT VERIFIED; другие вложенные состояния, реальный zoom/keyboard NOT VERIFIED |
| 7 Ошибки | PARTIAL | audit HTTP 500/recovery, partial batch, auth 401, 952da20 PASS b32b46a; library 404/409/500/network (683b07d) и cover partial contract 24738a4 NOT VERIFIED; остальные ошибки не исчерпаны |
| 8 Восстановление | PARTIAL | library failed draft, radar filter return, audit/censorship reload PASS b32b46a; поздние tag/lyrics ответы, save/reload 683b07d NOT VERIFIED; unsaved reload и другие filters/pages не доказаны, действуют существующие guard/подтверждения |
| 9 Фоновые задачи | PARTIAL | cover worker cancel/restart, audit progress backoff, radar worker, censorship lifecycle d6659b2 PASS b32b46a; все worker transitions не исчерпаны |
| 10 Фокус | PARTIAL | keyboard skip, trap/restore, radar/audit dialogs, preflight PASS b32b46a; editor tabs 49844a2 NOT VERIFIED, вложенные состояния и screen reader NOT VERIFIED |
| 11 Массовые операции | PARTIAL | audit partial cover/errors, 1001 выборка, READY/retry, concurrent MP3, aliases PASS b32b46a; c34c68a real import Go tests PASS (промежуточно), 24738a4 NOT VERIFIED; все interleavings не доказаны |
| 12 Безопасность файлов | PARTIAL | sandbox/race и подтверждения, KEX-34 duplicate transaction + legacy browser, literal/concurrent MP3 PASS b32b46a; bf15e26 и новый полный race NOT VERIFIED; полный RC не доказан |

### FR-трассировка всех применимых сценариев

Источник ID и исходных RC: [equivalence-matrix.md](equivalence-matrix.md). Матрица ниже фиксирует существующее доказательство, а не изменяет требования, MVP или статус миграции. B = baseline b32b46a / CI #48570834486; N = новый тест на коммитах выше, без полного PASS. PASS (B) относится только к указанному RC; PARTIAL означает покрытие части RC либо mock вместо реального пути; NOT VERIFIED означает отсутствие достаточного свидетельства. Playwright файлы находятся в frontend/tests; Go функции ниже — существующие имена тестов в указанных пакетах, если путь не уточнён. 41 применимый ID, 6 исключённых согласно исходной матрице.

| FR ID | Состояние | Конкретное доказательство / остаток |
|---|---|---|
| FR-DL-01 | PARTIAL B | downloader.spec.ts: supports artist discography selection, track/release source picking, and queue controls; downloader/feature_test.go: TestDownloader_CreateAndGetJob, TestDownloader_CreateBatch, TestDownloader_ValidationAndSecurity; не все браузерные invalid/batch ветви |
| FR-DL-02 | PASS B | downloader.spec.ts: runs preflight, polls progress to READY, shows tracks, and imports directly; downloader/preflight_test.go: TestDownloader_Preflight_DeduplicationAndSelection; downloader/audio_quality_test.go: TestSourceQuality_DL02_OnlySelectedTracksQueued |
| FR-DL-03 | PARTIAL B | downloader.spec.ts: supports artist discography selection, track/release source picking, and queue controls; downloader/manual_sources_test.go: TestManualSourceSelectionsSurviveReload, TestManualTrackSourceIsScopedToJob; ручная привязка всех backfill-вариантов в UI не доказана |
| FR-DL-04 | PARTIAL B | downloader/feature_test.go: TestDownloader_ReleaseCandidates_And_SwitchReleaseSource; downloader.spec.ts: supports artist discography selection, track/release source picking, and queue controls; граничные 85%/12 s не прослежены полностью |
| FR-DL-05 | PARTIAL B | downloader/manual_sources_test.go: TestWaitingSourceRequiresChoice, TestManualSourceSelectionsSurviveReload; downloader.spec.ts source picking; все manual/backfill binding ветви не доказаны |
| FR-DL-PREVIEW-01 | PARTIAL B | downloader/feature_test.go: TestDownloader_PreviewAudio_SubprocessMocking; downloader/preview_validation_test.go: TestFeaturesDownloader_ProcessSingleTrack_PreviewSnippetBlocked; start/stop/error реального UI не доказаны |
| FR-DL-06 | PARTIAL B | downloader/audio_quality_test.go: TestSourceQuality_DL05_SwitchSourceClearsAndRemeasures; downloader.spec.ts source picking; полный Clean/Explicit/stream error RC не доказан |
| FR-DL-07 | PARTIAL B | downloader/audio_quality_test.go: TestSourceQuality_DL07_CancelAndTimeout; downloader/feature_test.go: TestDownloader_ProcessTracks_CancellationWaitsForGoroutines; downloader.spec.ts: runs preflight, polls progress to READY, shows tracks, and imports directly; не все processing transitions |
| FR-DL-08 | PARTIAL B | downloader/feature_test.go: TestDownloader_QueuePauseResumeAndSummary, TestDownloader_RetryAndDeleteJob, TestDownloader_ClearQueueAndCompleted; frontend/src/features/downloader/downloader.test.tsx: displays HTTP 400 on unknown retry without misrepresenting as 404 and handles 404 on missing job; все queue actions/recovery в реальном UI не доказаны |
| FR-DL-09 | PARTIAL B/N | tageditor/feature_test.go: TestTagEditor_StagingPartialImportAndReplay; downloader/feature_test.go: TestDownloader_FinishImportRetainsUnselectedTracks; downloader/backfill_real_import_test.go: TestBackfillReservationThroughRealImport (Go tests PASS c34c68a); новый full не подтверждён |
| FR-DL-10 | PARTIAL B | filemanager/redownload_confirmation_test.go: TestRedownloadConfirmationRecoversFromSQLiteFailure, TestConcurrentRedownloadConfirmationPublishesOnce; frontend/src/features/downloader/downloader.test.tsx: handles explicit redownload request confirmation and replacement confirmation; полный E2E без mock не доказан |
| FR-DL-SC-01 | PASS B | soundcloud.spec.ts: searches, loads pages, opens details, keeps results on return, and queues once; downloader/soundcloud_dedup_test.go: TestSoundCloudEnqueueIsAtomicAndReusableAfterDelete, TestSoundCloudDedupAfterQueueRestart |
| FR-LIB-01 | PASS B | tageditor/feature_test.go: TestTagEditor_SaveTags_ID3v24NullSeparated; TestTagEditor_ReadTags_SingleTrack; library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft |
| FR-LIB-02 | PARTIAL B | audit/feature_test.go: TestAudit_RetagGenresPreservesOtherAssignmentsAndGuestArtists; TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes; не все sidecar interleavings |
| FR-LIB-03 | PARTIAL B/N | library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft; large folder keeps the mounted track rows bounded; late tag save acknowledges only the submitted draft and reload reads saved tags (N); многорелизный legacy редактор не перенесён |
| FR-LIB-04 | PARTIAL B | frontend/src/features/library/model.test.ts: replaces literal punctuation or regex only in selected rows; changes case without changing paths or other tags; library.spec.ts: renames only after server preview and explicit confirmation; полные преобразования/превью E2E не доказаны |
| FR-LIB-05 | PARTIAL B | tageditor/feature_test.go: TestTagEditor_DeezerCatalogSearch_WithContributors; audit.spec.ts: searches audit index and applies only a confirmed catalog tag match; manual 1:1 в новом редакторе и все источники не доказаны |
| FR-LIB-06 | PARTIAL B/N | tageditor/batch_edit_test.go: TestBatchEditTags_InPlacePartialAndCover, TestBatchEditTags_ReleaseAndValidation, TestBatchEditTags_ConditionalCoverAndPartialAliasContract (N); library.spec.ts: saving a cover refetches the displayed artwork; удаление обложки legacy не перенесено |
| FR-LIB-07 | PARTIAL B/N | internal/api/contract_lyrics_literal_path_test.go: TestContract_LyricsLiteralPaths; library.spec.ts: external lyrics stay a separate draft and use a literal path; late lyrics save and search cannot overwrite a newer draft (N); все provider/delete ветви не доказаны |
| FR-LIB-08 | PARTIAL B/N | organizer/organizer_test.go: TestMoveAlbum_MultipleReleasesSeparation, TestMoveAlbumIntoLiteralEditionAndTrackPaths (N); filemanager/feature_test.go: TestFileManager_RenameFile_AndCompanion; полный reorganize UI не доказан |
| FR-LIB-09 | PARTIAL B | filemanager/feature_test.go: TestFileManager_ListFiles, TestFileManager_DeleteFile_AndCleanup; library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft; удаление в новом React не перенесено, Back/Forward полный RC не доказан |
| FR-LIB-FOLDER-01 | PARTIAL B | filemanager/feature_test.go: TestFileManager_SearchDirectories; library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft; полный browser pagination/empty folder не доказан |
| FR-LIB-TRACK-01 | PASS B | library.spec.ts: filtering keeps the active track identity explicit; large folder keeps the mounted track rows bounded; TestFileManager_ListFiles |
| FR-LIB-10 | PASS B | scanner/index_consistency_test.go: TestFullScanPreservesReindexedMoveAndUnreadSubtree, TestRetryPendingDeletionAfterIndexError; audit.spec.ts: scan indicator remains visible until refresh and summary finish |
| FR-AUD-01 | PASS B | audit/summary_contract_test.go: TestAuditSummaryCountsMatchListsAndPages; audit.spec.ts: eight metrics navigate to lists and duplicate resolution keeps an explicit file |
| FR-AUD-02 | PARTIAL B | audit.spec.ts: safe individual and batch tag fixes preserve confirmation and update totals; genre batch is confirmed and summary follows server results; TestAuditLiteralPathsAndPartialFix, TestAuditRejectsStaleTagProposal, TestAudit_ConcurrentDuplicateResolutionDeletesOnlyOnce; см. остатки 31 замечания |
| FR-AUD-03 | PARTIAL B/N | audit.spec.ts: incomplete album queues only confirmed missing positions; TestBackfillReservationRejectsInFlightScannerSourceMove; TestBackfillReservationThroughRealImport (Go tests PASS c34c68a), новый literal target N; полный editor combined release RC не доказан |
| FR-AUD-04 | PARTIAL B | audit.spec.ts: censorship shows evidence and saves decision through separate endpoint; censorship run controls recover across category navigation and reload; TestCensorshipReevaluationKeepsDecisionHistoricalAndStreamsReference; полный provider quota/lifecycle не исчерпан |
| FR-AUD-LYR-01 | PASS B | audit.spec.ts: lyrics progress survives a temporary error and refreshes the summary on completion; TestContract_LyricsLiteralPaths |
| FR-AUD-COV-01 | PARTIAL B | audit.spec.ts: covers progress survives a temporary error and refreshes the summary on completion; TestBatchCoversCancelKeepsWorkerReservedUntilExit, TestBatchCoversSelectsAll1001MissingAlbums, TestBatchCoversReportsSidecarWriteFailure; все interleavings не исчерпаны |
| FR-AUD-DUP-01 | PASS B | audit/duplicate_safety_test.go: TestAudit_ExplicitDuplicateResolutionRequiresCurrentGroupAndMatchingFiles, TestAudit_ResolveDuplicatesPreservesLiteralPercentPaths; organizer/duplicate_transaction_test.go: TestDuplicateMergeProcessCrashPreservesRecovery, TestDuplicateCleanupRejectsConcurrentLyricsWriters; audit.spec.ts: eight metrics navigate to lists and duplicate resolution keeps an explicit file; scripts/playwright/audit.spec.ts real legacy gate PASS B |
| FR-AUD-PATH-01 | PASS B | TestAuditLiteralPathsAndPartialFix; audit.spec.ts: paths show loading and partial errors, update global count, and require confirmation |
| FR-AUD-GENRE-01 | PASS B | TestAuditGenreCorrectionPreservesConcurrentEditorChanges, TestAudit_RetagGenresPreservesOtherAssignmentsAndGuestArtists; audit.spec.ts: individual genre mutation targets one assignment and rejects stale selections |
| FR-AUD-ORG-01 | PARTIAL B/N | audit.spec.ts: artist conflicts and maintenance require explicit choice and confirmation; organizer/organizer_test.go: TestMoveAlbum_MultipleReleasesSeparation, TestMoveAlbumIntoLiteralEditionAndTrackPaths (N); реальный batch reorganize/старые пути не полностью прослежены |
| FR-AUD-NAVI-01 | PARTIAL B | TestNormalizeNavidromeLibraryPreservesLiteralPercentPath, TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes; audit.spec.ts: artist conflicts and maintenance require explicit choice and confirmation; все concurrent sidecars не доказаны |
| FR-AUD-ART-01 | PASS B | scanner/artist_conflicts_test.go: TestScannerResolvesHomonymByArtistID; audit.spec.ts: artist conflicts and maintenance require explicit choice and confirmation |
| FR-AUD-SEARCH-01 | PARTIAL B | audit.spec.ts: searches audit index and applies only a confirmed catalog tag match; filemanager/feature_test.go: TestFileManager_SearchLibrary; полный запрос релевантности реального audit index не доказан |
| FR-RADAR-01 | PASS B | radar.spec.ts: artist links are saved on server and artist scan uses existing contract; custom Deezer override can be cleared without copying inherited ID; internal/api/contract_group4_test.go: TestContract_Group4_RadarAndCatalog |
| FR-RADAR-02 | PARTIAL B | radar.spec.ts: pagination, detail API, absent tracklist and errors; atomic download transaction failure leaves release available, then hide and restore; polling survives navigation and failure, cancel waits for server completion; TestRadarSingleScanSharesAdmissionAndCancellation; полный реальный catalog/worker lifecycle не исчерпан |
| FR-RADAR-DETAIL-01 | PASS B | internal/api/contract_radar_release_detail_test.go: TestContract_RadarReleaseDetail; radar.spec.ts: pagination, detail API, absent tracklist and errors |
| FR-SEC-03 | PASS B | internal/api/contract_group1_test.go: TestContract_Group1_AuthAndMusicBrainzOAuth; auth.spec.ts: logs in from /app/account, sets strict httpOnly cookie, and returns to original route; logs out, keeps /api/auth/me at 200 authenticated:false, and redirects protected 401 back to route |

Исключены по исходному MVP: FR-DL-TOR-01 (stub), FR-PLAY-STREAM-01, FR-PLAY-01, FR-PLAY-02, FR-PLAY-LYR-01, FR-SEARCH-01 (отложены). Это не PASS и не новые задачи.

### Ручная приёмка владельцем — NOT VERIFIED

На изолированной тестовой медиатеке, не production. Зафиксировать устройство, ОС, браузер и результат по каждому пункту.

- [ ] Физический телефон Android/iOS в portrait и landscape: открыть загрузки/предпросмотр, аудит, радар, редактор тегов/текста; длинные названия, все действия доступны без непредусмотренной горизонтальной прокрутки.
- [ ] Открыть экранную клавиатуру в длинном редакторе/диалоге; активное поле, сохранение и закрытие доступны, фокус не теряется; после закрытия клавиатуры раскладка восстанавливается.
- [ ] Устройство с вырезом/системными панелями: проверить safe-area в обеих ориентациях; элементы не скрываются под системным UI.
- [ ] Настоящий browser/system zoom 200% и 400%, увеличение системного текста 200%: содержимое reflow, кнопки/поля доступны, фокус виден; не выдавать viewport-эмуляцию за этот тест.
- [ ] Screen reader (TalkBack/VoiceOver/NVDA): заголовки, названия действий, вкладки, список, ошибки, live progress, modal focus trap и restore; результат озвучивается и не дублируется.
- [ ] Ручная визуальная оценка, контраст в системных настройках/hover/disabled/transition и непротестированные WCAG 2.2 AA: читаемость, порядок фокуса, видимость ошибок и подтверждений.

### Остаток и admission к финальному ревью

Новые тесты ещё не имеют полного подтверждения на одном SHA. Локальный checkout/toolchain недоступны; GitHub Actions является источником исполнения, но предыдущие runs отменены concurrency. Не ослаблять gates и не переносить baseline на новый HEAD. Остатки: остальные существенные scanner/organizer/reservation и cover/APIC/LRC interleavings; полная матрица runtime/OpenAPI/aliases и условных ответов; оставшиеся lifecycle/reload/filters/errors, заполненные вложенные состояния и WCAG; FR строки PARTIAL выше (включая явно не перенесённые legacy функции, которые не исправлять неявным расширением миграции). Матрица прослеживает все ID, но не закрывает их исполнение. Для финального ревью нужны зелёный актуальный full, доказательства закрытия технических пробелов и явный учёт ручной приёмки. KEX-15 In Review; без merge, deploy, Codex или KEX-16.
