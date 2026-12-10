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

## Актуальная сверка после `96e8e83` — 2026-12-10

Проверенный HEAD `96e8e8374563bdf70d47b606305d1f6fbeb9e170`, develop `14f0b3e9f8f5d3381aab3354569e57262077435e`, отставание 0. [CI #48577640032](https://github.com/kex1tu/music_service/actions/runs/48577640032): SUCCESS, журнал Verify & build подтверждает `RESULT full: 13 passed, 0 failed/blocked`, Playwright 133 PASS, 0 FAIL/SKIP/FLAKY, Go race, production build, Doccheck, OpenAPI/API types и legacy gate. Все тесты до этого SHA подтверждены в их конкретных границах. Это заменяет прежние pending статусы; не переносить результат на новые коммиты.

После зелёного SHA опубликованы три адресные регрессии: `d955d1c` — поиск физических папок, offset reset, пустая папка, literal URL и Back/Forward; `f50b63b` — блокировка резервирования при pending удалении родительского каталога реальным scanner.DeletePath и восстановление после отказа; `7263650` — буквальный путь audit batch lyrics через production scanner/lyrics writer, сохранность соседнего LRC и MP3. Эти тесты требуют нового full CI. Локально checkout/DNS и Go 1.26/pnpm недоступны, не выдавать новый HEAD за проверенный.

### Матрица 31 замечания — актуальная классификация

PASS = указанное доказательство успешно выполнено на 96e8e83; TEST GAP = конкретный существенный сценарий пока не подтверждён (в том числе новый тест, ожидающий исполнения). DEFECT = обнаружено конкретное несоответствие. Не считать неперебранные теоретические interleavings блокером сами по себе. Независимое ревью ещё не выполнено.

| ID | Доказательство | Состояние / остаток |
|---|---|---|
| KEX-13 P1-1 | TestAuditLiteralPathsAndPartialFix; TestNormalizeNavidromeLibraryPreservesLiteralPercentPath; TestContract_LyricsLiteralPaths; TestBackfillCoverUsesLiteralPercentAlbumAndTrackPaths; TestMoveAlbumIntoLiteralEditionAndTrackPaths; новый TestBatchLyricsUsesLiteralIndexedPath | TEST GAP — новая регрессия batch writer 7263650 ожидает CI; риск изменения декодированного соседа; блокирует техническую приёмку до исполнения |
| KEX-13 P1-2 | TestAuditGenreCorrectionPreservesConcurrentEditorChanges | PASS (96e8e83) |
| KEX-13 P1-3 | TestAuditRejectsStaleTagProposal | PASS (96e8e83) |
| KEX-13 P1-4 | TestCensorshipAudioRejectsReplacedTrack | PASS (96e8e83) |
| KEX-13 P1-5 | TestVerifiedBackfillQueueRejectsStaleAndConcurrentSelections, TestAuditExplicitBackfillRequiresFreshCatalog | PASS (96e8e83) |
| KEX-13 P1-6 | audit.spec.ts: lyrics/covers progress survives a temporary error and refreshes the summary on completion (уход во всю медиатеку); censorship run controls recover across category navigation and reload; TestBatchCoversCancelKeepsWorkerReservedUntilExit | PASS — active/re-entry, ошибка и terminal summary, reload и queued/paused/retry цензуры, отмена worker. Не требовать искусственного перебора |
| KEX-13 P2-1 | TestAuditLiteralPathsAndPartialFix; audit paths partial errors | PASS (96e8e83) |
| KEX-13 P2-2 | audit pagination, global safe count | PASS (96e8e83) |
| KEX-13 P2-3 | TestCensorshipAudioRejectsReplacedTrack; audit browser evidence; a5d84d9 | PASS (96e8e83, реальная повторная оценка и Range эталона) |
| KEX-13 P2-4 | audit pending mutation across navigation | PASS (96e8e83, UI) |
| KEX-13 N-P1-1 | TestBackfillReservationRejectsInFlightScannerSourceMove; новый TestBackfillReservationRejectsPendingAncestorDeletion | TEST GAP — новый f50b63b проверяет ancestor/delete_kind=2 и восстановление после отказа; риск admission по устаревшему индексу; до CI не закрывать |
| KEX-13 N-P1-2 | TestBackfillReservationThroughReadyRetryAndCleanup; TestBackfillReservationThroughRealImport; TestMoveAlbumIntoLiteralEditionAndTrackPaths | PASS — реальный importer READY/PARTIAL_READY, partial, staging MP3/LRC, retry/cleanup и SQLite на 96e8e83; импорт не моделируется в новом тесте |
| KEX-13 N-P1-3 | TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes | PASS — два порядка writer, конкурентный редактор, ID3/APIC/audio/LRC/sidecar и индекс; штатные писатели, не произвольное внешнее вмешательство |
| KEX-13 N-P1-4 | TestBatchCoversCancelKeepsWorkerReservedUntilExit (2d37c0d) | PASS (96e8e83, worker) |
| KEX-13 N-P2-1 | TestAuditTagIssuesLiveSnapshotAfterExternalEdit (aa4da01) | PASS (96e8e83, прежний FAIL исправлен для проверенного сценария) |
| KEX-13 N-P2-2 | TestBatchCoversSelectsAll1001MissingAlbums, TestBatchCoversReportsSidecarWriteFailure | PASS (96e8e83, выборка/partial, не 1001 вызов provider) |
| KEX-13 N-P2-3 | TestCatalogCoverRejectsStaleBeforeAndDuringDownload; TestCatalogCoverConcurrentPublicationKeepsExistingSidecar; TestCatalogCoverRejectsInvalidOrOversizedResponsesBeforeMutation | PASS — stale до/после HTTP, конкурирующая публикация, invalid/oversize, сохранность MP3/APIC и sidecar |
| KEX-13 N-P2-4 | TestContract_AuditVersionedWritesAndPartialAliases; legacy-audit.test.ts; TestBatchEditTags_ConditionalCoverAndPartialAliasContract; TestCensorshipReevaluationKeepsDecisionHistoricalAndStreamsReference | DEFECT — в OpenAPI canonical download-missing ссылается на тот же необязательный DownloadMissingRequest, что legacy, хотя modern handler требует path, positions и deezer_album_id (400/409); censorship decision schema не описывает условие hash (аудио обязательно для nonempty decision, reference при наличии). Runtime tests и types diff PASS, но не устраняют это расхождение. Нужна точная схема/генерация типов; риск некорректного запроса клиента, блокирует приёмку контракта |
| KEX-14 P1-1 | radar.spec.ts pagination, DB feed | PASS (96e8e83) |
| KEX-14 P1-2 | TestRadarCancelKeepsWorkerActiveUntilTerminal | PASS (96e8e83) |
| KEX-14 P1-3 | TestRadarDownloadAtomicReceiptAndReplay, browser lost response | PASS (96e8e83) |
| KEX-14 P1-4 | TestRadarDownloadSourceChangeAndConfirmedReplay | PASS (96e8e83) |
| KEX-14 P2-1 | radar browser polling/re-entry | PASS (96e8e83, UI) |
| KEX-14 P2-2 | radar browser filter return | PASS (96e8e83) |
| KEX-14 P2-3 | radar browser clear override | PASS (96e8e83) |
| KEX-14 R1 | TestRadarSingleScanSharesAdmissionAndCancellation | PASS (96e8e83) |
| KEX-14 R2 | TestRadarDownloadSourceChangeAndConfirmedReplay | PASS (96e8e83) |
| KEX-14 N1 | TestRadarDownloadSourceChangeAndConfirmedReplay; terminal retry | PASS (96e8e83, active dedup / intentional retry) |
| KEX-14 N2 | legacy-radar.test.ts | PASS (96e8e83) |
| KEX-14 N3 | TestRadarDownloadSourceChangeAndConfirmedReplay | PASS (96e8e83, confirmed retry) |
| KEX-14 N4 | TestRadarMergePreservesBothDownloadReceipts, TestRadarDownloadMergedReceiptDoesNotCreateAnotherJob | PASS (96e8e83) |

### Матрица 12 критериев

| № | Состояние | Доказательство / остаток, риск |
|---|---|---|
| 1 Vitest | PASS | full 96e8e83, включая legacy-audit и model/client tests |
| 2 Playwright | TEST GAP | 133/133 на 96e8e83; недостающие preview/manual binding и folder pages отмечены в FR, новый folder test ожидает CI |
| 3 Адаптивность | MANUAL VERIFICATION | 11 ширин, clipping/actionability, заполненные lyrics/preflight PASS; ручная визуальная оценка не выполнена |
| 4 WCAG AA | MANUAL VERIFICATION | axe заполненных форм, alerts, progress и фокус PASS; screen reader и остаток WCAG не проверены |
| 5 Мобильная адаптивность | MANUAL VERIFICATION | 11 ширин/short landscape PASS; физические устройства и safe-area не проверены |
| 6 Сложные мобильные состояния | MANUAL VERIFICATION | populated Pre-Flight, lyrics/editor tabs, viewport reflow и 200% текст PASS; настоящая клавиатура и zoom отдельно |
| 7 Ошибки | TEST GAP | library 404/409/500/network, 401 и partial errors PASS; ошибка аудиопредпросмотра без выбора источника не доказана |
| 8 Восстановление | TEST GAP | поздние tag/lyrics save/search и guard PASS; новая регрессия Back/Forward ожидает CI; сохранение несохранённого черновика после подтверждённого ухода/reload не доказано как согласованное требование — не обещать persistence сверх guard без решения |
| 9 Фоновые задачи | PASS | audit lyrics/covers across section, censorship queued/paused/retry/reload, radar cancel/re-entry/lost response; worker cancel regression PASS |
| 10 Фокус | PASS | keyboard skip, trap/restore, radar/audit dialogs, editor keyboard tabs PASS; screen reader отдельно в №4 |
| 11 Массовые операции | PASS | 1001 выборка, partial HTTP 207/alias, real import, reservation cleanup, concurrent writers PASS; отдельно незавершённые FR и контракт |
| 12 Безопасность файлов | TEST GAP | sandbox/race, duplicate transaction + legacy, literal target and concurrent MP3 PASS; новые ancestor и batch lyrics ожидают CI; удаление в React не перенесено (FR-LIB-09) |

### FR-трассировка 41 применимого сценария

Источник исходных RC и MVP: [equivalence-matrix.md](equivalence-matrix.md), [decisions.md](decisions.md). 14 прежних PASS сохранены; классификация 27 PARTIAL ниже по конкретному RC и риску. TEST GAP здесь означает доказательство существенного сценария недостаточно, а не воспроизведённый дефект. MIGRATION GAP требует решения о реализации/изменении утверждённого MVP; legacy доступен, это не согласованное исключение. PASS не заменяет независимую проверку. Сценарии с новыми тестами не PASS до нового CI.

| FR ID | Состояние | Конкретное доказательство / остаток |
|---|---|---|
| FR-DL-01 | TEST GAP | downloader.spec.ts: supports artist discography selection, track/release source picking, and queue controls; downloader/feature_test.go: TestDownloader_CreateAndGetJob, TestDownloader_CreateBatch, TestDownloader_ValidationAndSecurity. Валидная одиночная/пакетная ссылка: UI invalid batch → ошибка без появления задачи. Риск ложной постановки; browser test требуется. |
| FR-DL-02 | PASS | downloader.spec.ts: runs preflight, polls progress to READY, shows tracks, and imports directly; downloader/preflight_test.go: TestDownloader_Preflight_DeduplicationAndSelection; downloader/audio_quality_test.go: TestSourceQuality_DL02_OnlySelectedTracksQueued |
| FR-DL-03 | TEST GAP | downloader.spec.ts: supports artist discography selection, track/release source picking, and queue controls; downloader/manual_sources_test.go: TestManualSourceSelectionsSurviveReload, TestManualTrackSourceIsScopedToJob. Ручной bind backfill конкретной позиции через UI после reload; риск неверного источника. |
| FR-DL-04 | TEST GAP | downloader/feature_test.go: TestDownloader_ReleaseCandidates_And_SwitchReleaseSource; downloader.spec.ts: supports artist discography selection, track/release source picking, and queue controls. Релиз ниже 85% и пограничное отклонение 12 s: запрет автоматического сопоставления при сохранении ручного выбора; риск неверной записи. |
| FR-DL-05 | TEST GAP | downloader/manual_sources_test.go: TestWaitingSourceRequiresChoice, TestManualSourceSelectionsSurviveReload; downloader.spec.ts source picking. Ручная ссылка для WAITING_SOURCE/backfill, отказ stale binding и восстановление; риск неправильного источника. |
| FR-DL-PREVIEW-01 | TEST GAP | downloader/feature_test.go: TestDownloader_PreviewAudio_SubprocessMocking; downloader/preview_validation_test.go: TestFeaturesDownloader_ProcessSingleTrack_PreviewSnippetBlocked. Start/stop/error реального UI preview; при stream failure не выбирать источник. Риск ложного выбора. |
| FR-DL-06 | TEST GAP | downloader/audio_quality_test.go: TestSourceQuality_DL05_SwitchSourceClearsAndRemeasures; downloader.spec.ts source picking. При ошибке потока UI предлагает смену версии/источника, отображает Clean/Explicit. Риск неверной версии. |
| FR-DL-07 | TEST GAP | downloader/audio_quality_test.go: TestSourceQuality_DL07_CancelAndTimeout; downloader/feature_test.go: TestDownloader_ProcessTracks_CancellationWaitsForGoroutines; downloader.spec.ts: runs preflight, polls progress to READY, shows tracks, and imports directly. Реальный UI отменяет DOWNLOADING/PROCESSING и наблюдает terminal, прогресс не сбрасывается до terminal. Риск лишней операции. |
| FR-DL-08 | TEST GAP | downloader/feature_test.go: TestDownloader_QueuePauseResumeAndSummary, TestDownloader_RetryAndDeleteJob, TestDownloader_ClearQueueAndCompleted; frontend/src/features/downloader/downloader.test.tsx: displays HTTP 400 on unknown retry without misrepresenting as 404 and handles 404 on missing job. Browser cancel/retry/clear, включая отказ удаления READY, без ложного success; риск потери staged job. |
| FR-DL-09 | PASS | tageditor/feature_test.go: TestTagEditor_StagingPartialImportAndReplay; downloader/feature_test.go: TestDownloader_FinishImportRetainsUnselectedTracks; downloader/backfill_real_import_test.go: TestBackfillReservationThroughRealImport (Go tests PASS c34c68a). Реальный import и непринятый staging подтверждены c34c68a + браузерный прямой import, полный CI 96e8e83. Отдельно combined editor gap FR-AUD-03. |
| FR-DL-10 | TEST GAP | filemanager/redownload_confirmation_test.go: TestRedownloadConfirmationRecoversFromSQLiteFailure, TestConcurrentRedownloadConfirmationPublishesOnce; frontend/src/features/downloader/downloader.test.tsx: handles explicit redownload request confirmation and replacement confirmation. После сбоя confirm UI показывает ошибку и исходник доступен; backend race/SQLite тесты подтверждены, browser lost-response/ошибка замены не доказаны. |
| FR-DL-SC-01 | PASS | soundcloud.spec.ts: searches, loads pages, opens details, keeps results on return, and queues once; downloader/soundcloud_dedup_test.go: TestSoundCloudEnqueueIsAtomicAndReusableAfterDelete, TestSoundCloudDedupAfterQueueRestart |
| FR-LIB-01 | PASS | tageditor/feature_test.go: TestTagEditor_SaveTags_ID3v24NullSeparated; TestTagEditor_ReadTags_SingleTrack; library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft |
| FR-LIB-02 | PASS | audit/feature_test.go: TestAudit_RetagGenresPreservesOtherAssignmentsAndGuestArtists; TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes. RC гостевые артисты/жанры подтверждён конкурентными writer и retag тестами; не требовать всех interleavings. |
| FR-LIB-03 | MIGRATION GAP | library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft; large folder keeps the mounted track rows bounded; late tag save acknowledges only the submitted draft and reload reads saved tags. Повторное чтение и поздний draft подтверждены. Многорелизный редактор legacy отсутствует: TagEditor привязан к одному path. Риск невозможности редактировать группы релизов. Требуется решение владельца; блокирует полную эквивалентность/переключение. |
| FR-LIB-04 | TEST GAP | frontend/src/features/library/model.test.ts: replaces literal punctuation or regex only in selected rows; changes case without changing paths or other tags; library.spec.ts: renames only after server preview and explicit confirmation. Regex/Case preview подтверждены unit, но selected rows → diff → фактический save неизбранных не затрагивает: E2E трансформации не доказан. Риск массовой правки чужой строки. |
| FR-LIB-05 | TEST GAP | tageditor/feature_test.go: TestTagEditor_DeezerCatalogSearch_WithContributors; audit.spec.ts: searches audit index and applies only a confirmed catalog tag match. CatalogPanel поддерживает ручной выбор дорожки, но нет browser evidence для Deezer/MusicBrainz manual 1:1 → save/reopen; риск неверного присвоения каталога. Отдельно приём временного релиза отмечен в исходной матрице. |
| FR-LIB-06 | MIGRATION GAP | tageditor/batch_edit_test.go: TestBatchEditTags_InPlacePartialAndCover, TestBatchEditTags_ReleaseAndValidation, TestBatchEditTags_ConditionalCoverAndPartialAliasContract; library.spec.ts: saving a cover refetches the displayed artwork. Применение обложки и HTTP 207 PASS. CoverPanel не имеет удаления APIC/локальной обложки, а исходная матрица требует удаление. Требуется решение владельца; блокирует эквивалентность. |
| FR-LIB-07 | PASS | internal/api/contract_lyrics_literal_path_test.go: TestContract_LyricsLiteralPaths; library.spec.ts: external lyrics stay a separate draft and use a literal path; late lyrics save and search cannot overwrite a newer draft. Сохранение внешнего LRC и reload read, literal path и поздний draft доказаны для RC. Новый batch literal regression отдельно P1-1; provider/delete не считать блокером этого RC без конкретного риска. |
| FR-LIB-08 | TEST GAP | organizer/organizer_test.go: TestMoveAlbum_MultipleReleasesSeparation, TestMoveAlbumIntoLiteralEditionAndTrackPaths; filemanager/feature_test.go: TestFileManager_RenameFile_AndCompanion. Штатный reorganize через UI → проверка нового канонического пути и cover.jpg; rename preview и literal organizer тесты подтверждены, связка переноса обложки с реальным reorg не доказана. |
| FR-LIB-09 | MIGRATION GAP | filemanager/feature_test.go: TestFileManager_ListFiles, TestFileManager_DeleteFile_AndCleanup; library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft. LibraryPage не предоставляет DELETE /files, хотя это явный MVP; Back/Forward тест d955d1c ожидает CI. Риск недоступной обязательной операции. Не включать деструктивный UI без согласования отдельной реализации. |
| FR-LIB-FOLDER-01 | TEST GAP | filemanager/feature_test.go: TestFileManager_SearchDirectories; library.spec.ts: finds literal percent folder, edits selected tags, and keeps failed draft. Новая browser регрессия d955d1c: offset 50, query reset, literal empty folder, Back/Forward; API TestFileManager_SearchDirectories. До CI не закрывать. |
| FR-LIB-TRACK-01 | PASS | library.spec.ts: filtering keeps the active track identity explicit; large folder keeps the mounted track rows bounded; TestFileManager_ListFiles |
| FR-LIB-10 | PASS | scanner/index_consistency_test.go: TestFullScanPreservesReindexedMoveAndUnreadSubtree, TestRetryPendingDeletionAfterIndexError; audit.spec.ts: scan indicator remains visible until refresh and summary finish |
| FR-AUD-01 | PASS | audit/summary_contract_test.go: TestAuditSummaryCountsMatchListsAndPages; audit.spec.ts: eight metrics navigate to lists and duplicate resolution keeps an explicit file |
| FR-AUD-02 | TEST GAP | audit.spec.ts: safe individual and batch tag fixes preserve confirmation and update totals; genre batch is confirmed and summary follows server results; TestAuditLiteralPathsAndPartialFix, TestAuditRejectsStaleTagProposal, TestAudit_ConcurrentDuplicateResolutionDeletesOnlyOnce. Основные исправления подтверждены; batch lyrics literal и ancestor admission имеют новые тесты, schema mismatch N-P2-4 отдельно. Остаток не обозначать как полный PASS. |
| FR-AUD-03 | MIGRATION GAP | audit.spec.ts: incomplete album queues only confirmed missing positions; TestBackfillReservationRejectsInFlightScannerSourceMove; TestBackfillReservationThroughRealImport (Go tests PASS c34c68a), новый literal target N. Очередь и real import PASS. AuditCategory ведёт к legacy /?tagEditorJob=... для полного релиза, а не к React editor. RC combined existing+downloaded в новом UI не реализован; требуется решение владельца. |
| FR-AUD-04 | TEST GAP | audit.spec.ts: censorship shows evidence and saves decision through separate endpoint; censorship run controls recover across category navigation and reload; TestCensorshipReevaluationKeepsDecisionHistoricalAndStreamsReference. Censorship re-evaluation и неизменность MP3/LRC PASS. RC облачный этап не запускается без квоты — отдельное подтверждение конкретной ветви отсутствует в текущей трассировке; риск вызова внешнего сервиса сверх квоты. |
| FR-AUD-LYR-01 | PASS | audit.spec.ts: lyrics progress survives a temporary error and refreshes the summary on completion; TestContract_LyricsLiteralPaths |
| FR-AUD-COV-01 | PASS | audit.spec.ts: covers progress survives a temporary error and refreshes the summary on completion; TestBatchCoversCancelKeepsWorkerReservedUntilExit, TestBatchCoversSelectsAll1001MissingAlbums, TestBatchCoversReportsSidecarWriteFailure. RC progress до terminal, transient 500, уход/возврат, summary; worker cancel/1001/partial sidecar подтверждены. |
| FR-AUD-DUP-01 | PASS | audit/duplicate_safety_test.go: TestAudit_ExplicitDuplicateResolutionRequiresCurrentGroupAndMatchingFiles, TestAudit_ResolveDuplicatesPreservesLiteralPercentPaths; organizer/duplicate_transaction_test.go: TestDuplicateMergeProcessCrashPreservesRecovery, TestDuplicateCleanupRejectsConcurrentLyricsWriters; audit.spec.ts: eight metrics navigate to lists and duplicate resolution keeps an explicit file; scripts/playwright/audit.spec.ts real legacy gate PASS B |
| FR-AUD-PATH-01 | PASS | TestAuditLiteralPathsAndPartialFix; audit.spec.ts: paths show loading and partial errors, update global count, and require confirmation |
| FR-AUD-GENRE-01 | PASS | TestAuditGenreCorrectionPreservesConcurrentEditorChanges, TestAudit_RetagGenresPreservesOtherAssignmentsAndGuestArtists; audit.spec.ts: individual genre mutation targets one assignment and rejects stale selections |
| FR-AUD-ORG-01 | TEST GAP | audit.spec.ts: artist conflicts and maintenance require explicit choice and confirmation; organizer/organizer_test.go: TestMoveAlbum_MultipleReleasesSeparation, TestMoveAlbumIntoLiteralEditionAndTrackPaths; реальный batch reorganize/старые пути не полностью прослежены. Browser подтверждение + literal move; real batch reorganize и исчезновение старого пути после операции не прослежены одним конкретным доказательством. |
| FR-AUD-NAVI-01 | PASS | TestNormalizeNavidromeLibraryPreservesLiteralPercentPath, TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes; audit.spec.ts: artist conflicts and maintenance require explicit choice and confirmation. Literal percent, конкурентные MP3, ID3/APIC/LRC/sidecar и индекс, browser подтверждение/отчёт. RC сохранности подтверждён. |
| FR-AUD-ART-01 | PASS | scanner/artist_conflicts_test.go: TestScannerResolvesHomonymByArtistID; audit.spec.ts: artist conflicts and maintenance require explicit choice and confirmation |
| FR-AUD-SEARCH-01 | TEST GAP | audit.spec.ts: searches audit index and applies only a confirmed catalog tag match; filemanager/feature_test.go: TestFileManager_SearchLibrary. UI отображает audit search и подтверждённый catalog match; нет явно сопоставленного real audit-index query с положительным и отрицательным результатом. Риск нерелевантной выдачи. |
| FR-RADAR-01 | PASS | radar.spec.ts: artist links are saved on server and artist scan uses existing contract; custom Deezer override can be cleared without copying inherited ID; internal/api/contract_group4_test.go: TestContract_Group4_RadarAndCatalog |
| FR-RADAR-02 | PASS | radar.spec.ts: pagination, detail API, absent tracklist and errors; atomic download transaction failure leaves release available, then hide and restore; polling survives navigation and failure, cancel waits for server completion; TestRadarSingleScanSharesAdmissionAndCancellation. RC лента/pagination, статус/hide/restore, дискография, worker lifecycle, active dedup/receipt подтверждены; detail отдельно FR-RADAR-DETAIL-01. |
| FR-RADAR-DETAIL-01 | PASS | internal/api/contract_radar_release_detail_test.go: TestContract_RadarReleaseDetail; radar.spec.ts: pagination, detail API, absent tracklist and errors |
| FR-SEC-03 | PASS | internal/api/contract_group1_test.go: TestContract_Group1_AuthAndMusicBrainzOAuth; auth.spec.ts: logs in from /app/account, sets strict httpOnly cookie, and returns to original route; logs out, keeps /api/auth/me at 200 authenticated:false, and redirects protected 401 back to route |

### Ручная приёмка владельцем — NOT VERIFIED

На изолированной тестовой медиатеке, не production. Зафиксировать устройство, ОС, браузер и результат по каждому пункту.

- [ ] Физический телефон Android/iOS в portrait и landscape: открыть загрузки/предпросмотр, аудит, радар, редактор тегов/текста; длинные названия, все действия доступны без непредусмотренной горизонтальной прокрутки.
- [ ] Открыть экранную клавиатуру в длинном редакторе/диалоге; активное поле, сохранение и закрытие доступны, фокус не теряется; после закрытия клавиатуры раскладка восстанавливается.
- [ ] Устройство с вырезом/системными панелями: проверить safe-area в обеих ориентациях; элементы не скрываются под системным UI.
- [ ] Настоящий browser/system zoom 200% и 400%, увеличение системного текста 200%: содержимое reflow, кнопки/поля доступны, фокус виден; не выдавать viewport-эмуляцию за этот тест.
- [ ] Screen reader (TalkBack/VoiceOver/NVDA): заголовки, названия действий, вкладки, список, ошибки, live progress, modal focus trap и restore; результат озвучивается и не дублируется.
- [ ] Ручная визуальная оценка, контраст в системных настройках/hover/disabled/transition и непротестированные WCAG 2.2 AA: читаемость, порядок фокуса, видимость ошибок и подтверждений.

### Остаток и admission к финальному ревью

31: 28 PASS, 2 TEST GAP (новые тесты), 1 DEFECT. 12: 4 PASS, 4 TEST GAP, 4 MANUAL VERIFICATION. 41: 20 PASS, 17 TEST GAP, 4 MIGRATION GAP. Это предварительная классификация по текущим доказательствам, не утверждение о воспроизведении каждого оставшегося пробела. Шесть исключённых MVP ID: FR-DL-TOR-01 (stub), FR-PLAY-STREAM-01, FR-PLAY-01, FR-PLAY-02, FR-PLAY-LYR-01, FR-SEARCH-01 (отложены; legacy сохраняется). Не объявлять их PASS или применять исключение к обязательным FR.

Решение владельца требуется по многорелизному редактору, приёму полного временного/backfill релиза через React, удалению обложек и файлов. Они не входят в перечень исключений; migration-plan §10 требует реализации либо явного пересмотра требований до переключения. KEX-15 может выделить техническую приёмку перенесённого scope, но не объявлять функциональную эквивалентность без разрешения. Остаток автоматизируемых TEST GAP и DEFECT выше не закрыт; приоритет contract mismatch, потеря/ошибка выбора источника, очередь/cleanup и файловые операции. Новые тесты требуют полного актуального CI. Без Codex, merge, production, KEX-16; Linear In Review. Финальное независимое read-only ревью только после закрытия существенных технических пробелов и зелёного HEAD.


## Расширение L-плана — утверждено владельцем 2026-12-10

Предыдущие таблицы сохраняются как исторический срез. Владелец разрешил реализацию четырёх обязательных MIGRATION GAP до переключения frontend, без изменения критериев, Codex, merge и production. KEX-16 не начинается.

### Опубликованная реализация (ещё не приёмка)

| ID | Коммит | Изменение / доказательство |
|---|---|---|
| N-P2-4 | 8e3651a | Разделены canonical и legacy backfill request; условия хешей решения цензуры уточнены; generated TS приведён в соответствие вручную, требуется генерация/diff в CI. |
| FR-LIB-09 | bb5eae9 | Явное удаление выбранных MP3, literal MUSIC_DIR-only, журнал индекса, защита staging/соседних файлов; Go + Playwright (cancel, потеря ответа, reload). |
| FR-LIB-06 | 9246321, 55177cf | Удаление APIC/sidecar, scope selected tracks или целая папка, подтверждение; raw ID3 frames/audio сохраняются, Go + Playwright. |
| FR-LIB-03 | f21d31b | Многорелизный редактор физических папок, независимые drafts/selection/save, защита навигации, Playwright. |
| FR-AUD-03 | be7b94a | React combined backfill editor, локальные и staged дорожки, проверка job/position/target, раздельные save/import, частичная приёмка, retry и reload остатка; Playwright. |
| FR-DL-PREVIEW-01 | 62cc805 | Игнорирование stale audio callbacks, start/stop/error без автоматического выбора источника. |
| FR-LIB-04 | 769c62f | Regex selected rows → diff → save → reload. |
| FR-LIB-05 | e2f3b3c | Ручное соответствие Deezer 1:1, сохранение выбранной строки, reload. |
| FR-AUD-SEARCH-01 | ed47f3e | Реальный SQLite audit index, positive/negative query обоих aliases. |
| FR-AUD-ORG-01 | a45bb9f | Реальная пакетная реорганизация MP3/LRC/track JPG и очистка старых путей/индекса. |
| FR-DL-01 | 9e3ac29 | Некорректный batch не создаёт задач, UI сохраняет ввод и показывает ошибку. |

### Подтверждённая база и оставшаяся приёмка

CI [48582985203](https://github.com/kex1tu/music_service/actions/runs/48582985203) на bcaad54: full 13/13, Playwright 134 passed, 0 failed/skipped/flaky. P1-1 (literal batch lyrics), N-P1-1 (ancestor deletion admission) и FR-LIB-FOLDER-01 подтверждены. FR-AUD-04: существующий TestCensorshipPauseResumeAndQuota подтверждает запрет вызова провайдера при исчерпанной квоте. FR-DL-04: существующие TestFullReleaseMatcher_IntroOrBonusMissing_Threshold85, TestFullReleaseMatcher_RejectWrongAlbum, TestFullReleaseMatcher_DurationMismatchReject и TestAutoSelectReleaseCoverageAndAmbiguity покрывают порог/отказ при превышении duration delta; точная граница 12/13 отдельно не доказана.

31 замечание: 30 PASS на подтверждённой базе, N-P2-4 исправление опубликовано, но не принято. 12 критериев: 4 PASS, 4 TEST GAP, 4 MANUAL VERIFICATION до актуального CI. 41 FR: 22 PASS на подтверждённой базе, 15 TEST GAP (включая новые тесты, ожидающие CI), 4 MIGRATION GAP с опубликованными реализациями, ещё не принято. Не переносить PASS старого HEAD на новый автоматически.

Остаток: FR-DL-03/05 browser manual binding/stale/reload; FR-DL-06 stream failure/version; FR-DL-07/08 cancel/retry/clear; FR-DL-10 UI replacement failure; FR-LIB-08 shared cover при canonical move (новый batch reorg проверяет track sidecar); FR-AUD-02/N-P2-4 актуальная генерация OpenAPI и CI. FR-LIB-03: физические папки и новый staging редактор опубликованы, результат staging группировки и READY/all переходов ждёт текущего CI. FR-LIB-06 fail closed для неподдерживаемых ID3 flags/версий; не согласованное исключение. FR-AUD-03 recovery relocated draft после reload и потерянного ответа не полностью доказан. Требуется проверить состав sidecar и общие cover/folder изображения при FR-LIB-09. Не объявлять эти остатки закрытыми.

Локальный checkout/toolchain недоступен: GitHub DNS, Go 1.26/pnpm; изменения выполнены через GitHub connector, проверка исполнения — Actions. Финальное независимое read-only ревью только после закрытия существенных остатков и зелёного CI на актуальном HEAD. KEX-15 In Review; merge, deploy, KEX-16 запрещены.

## Текущая проверка после расширения L-плана — 2026-12-10

Предыдущие три матрицы — исторические доказательства, не текущая приёмка. [CI 48591394564](https://github.com/kex1tu/music_service/actions/runs/48591394564) на c540a99: 11/13 PASS; api-types FAIL; Playwright 139 PASS / 2 FAIL / 0 SKIP / 0 FLAKY. Go tests/race, doccheck и production build прошли на этом HEAD. Исправления 9c052f2 (regex accessible name), 160e464 (backfill editor сохраняет DOM при refetch) и 55096c7 (ограниченный вывод точного diff генерации, gate неизменён) опубликованы, результат исполнения ещё не подтверждён. d3b7865 добавляет отдельный release-assignment тест на ±12/13 секунд, включая неизменную соседнюю позицию. [CI 48595017935](https://github.com/kex1tu/music_service/actions/runs/48595017935) на 55096c7 отменён новым push после api-types FAIL; Go/race/doccheck/build PASS, Playwright не завершён. Реальный diff показал перемещение DownloadMissingRequest из позиции перед BackfillJobInfo к позиции перед BatchJobResponse (11 строк без изменения полей). fea8129 применяет именно этот diff; генерация ещё не подтверждена на новом HEAD.

| Матрица | Подтверждённая прежняя база | Текущие блокеры (не PASS) |
|---|---|---|
| 31 замечание | 30 PASS | N-P2-4 DEFECT: api-types FAIL на 55096c7; fea8129 исправляет точный diff, ждёт CI |
| 12 критериев | 4 PASS, 4 TEST GAP, 4 MANUAL VERIFICATION | Поведенческие регрессии regex и backfill: fixes pending; полная эквивалентность/восстановление/безопасность не подтверждены |
| 41 FR | 22 PASS, 15 TEST GAP, 4 MIGRATION GAP | Четыре migration-пункта частично реализованы, ни один не принят полностью; новые доказательства требуют текущего CI |

| Остаток | Классификация и точная проверка |
|---|---|
| FR-DL-03/05 | TEST GAP: ручной binding, stale, reload, выбор позиции backfill |
| FR-DL-04 | TEST GAP: d3b7865 ждёт исполнения. EvaluateTrackDurationBoundary уже проверяет отдельную оценку; текущий порог max(12 s, 8%) для длинных треков шире исторического текста DL-04, алгоритм не менялся |
| FR-DL-06/07/08/10 | TEST GAP: stream failure, replacement failure, cancel/retry/clear, сохранение исходника и UI recovery |
| FR-LIB-03 | Реализация staging React опубликована (a531ad0 и последующие): READY/PARTIAL_READY, очередь и «В теги всё» больше не используют legacy; metadata grouping, независимые tags/covers, выбранный импорт. Pending CI и проверка полной эквивалентности, не PASS |
| FR-LIB-06/09 | MIGRATION GAP, implementation pending acceptance: проверить unsupported ID3 fail closed, сохранение всех не-APIC фреймов, полный sidecar набор, невыбранные MP3 и общую обложку |
| FR-LIB-08 | TEST GAP: общий cover.jpg при canonical reorg, не только track JPG |
| FR-AUD-03 | DEFECT/MIGRATION GAP: partial progress в WeakMap теряется после reload; relocated retry использует исходный ResolvedTrack вместо отправленного draft. Нельзя автоматически повторять неизвестный результат по предположительному destination path. Требуется безопасное восстановление по подтверждённой сервером идентичности и регрессия lost response/reload |
| FR-AUD-02 / N-P2-4 | DEFECT: реальный generation diff получен, fea8129 приводит порядок generated schemas к результату генератора; подтвердить zero diff и Go/TS контракт на актуальном HEAD |
| FR-LIB-04, FR-LIB-05, FR-AUD-SEARCH-01, FR-AUD-ORG-01, FR-DL-01 | Реализация/тесты опубликованы; regex fix pending CI; положительные старые проверки не переносить автоматически |
| Ручная приёмка | NOT VERIFIED, прежний чек-лист без изменений; исключения только шесть ранее согласованных MVP ID |

Локальная среда не позволяет исполнить полный checkout/toolchain; проверка через Actions. Не начинать независимое ревью до полного зелёного CI на актуальном HEAD и устранения существенных пробелов. Linear In Review, PR открыт; merge, deploy, переключение frontend и KEX-16 запрещены.

### Staging React — дополнительная реализация FR-LIB-03

По поручению владельца все три перехода из React downloader переведены на /library/staging (один job или all=1); backfill открывает существующий React combined editor с фиксированной целью. Обычные READY/PARTIAL_READY сгруппированы по album artist/album (без учёта регистра), синглы — по исполнителю; группы имеют отдельные tags/covers, выбор дорожек и импорт через существующий /tags/batch. Массовое действие выполняет раздельные запросы по job и группе; finishImport только после подтверждения всех выбранных/оставшихся файлов, неопределённые результаты блокируют дальнейший импорт этой задачи в текущей сессии.

Регрессии: staging-editor.spec.ts (4 сценария: all, partial/retry, stale/foreign path, relocated error) и TestSaveBatchSelectedStagingReleaseKeepsOtherTracksAndCovers. Старый href в downloader.spec.ts обновлён. a531ad0 — маршруты/редактор, fa808d2/520087a — браузерные тесты, 80d4a51 — реальные файлы, 5a71ffc/10b398b/a0feed4/d8e59b2 — стабилизация общей метаинформации/тесты, 5f21722 — перенос длинных путей. CI прежних SHA 21bd2de и a531ad0 отменён новыми push; полный текущий CI ещё не подтверждён.

Ограничения: backfill из all — отдельные React-ссылки, не общий массовый импорт с обычными релизами; безопасное восстановление после reload/lost response остаётся FR-AUD-03. Выбранные cover URL используют существующий контракт, который не сообщает отдельный результат загрузки обложки. Полное переиспользование возможностей TagEditor и физическая приёмка не доказаны. Не отмечать FR-LIB-03 PASS до актуальных тестов и проверки эквивалентности. Без merge/production/KEX-16.
