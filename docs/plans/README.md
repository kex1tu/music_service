# Планы

| Задача | Статус | Примечание |
| --- | --- | --- |
| [KEX-36: аудит E2E-покрытия](kex-36-e2e-coverage.md) | active | Матрица DL/LIB/AUD/RADAR/PLAY и реальные React→Go сценарии |
| [KEX-15: комплексная приёмка React frontend](frontend-redesign/kex-15-frontend-acceptance.md) | active | L-план утверждён 2026-12-09: покрытие, ревью KEX-13/14, axe и переход CI на full |
| [KEX-35: распараллеливание CI](kex-35-ci-parallelization.md) | active | Сбор метрик, Go/Playwright sharding и fail-closed gate |
| [KEX-41: Docker, Compose и CI-контейнеризация](kex-41-docker.md) | active | Один production image, persistent bind mounts, non-root и обязательный Docker gate; app/auth smoke после KEX-40 |
| [KEX-33: изоляция CI и deploy](kex-33-ci-workflow-isolation.md) | active | Согласованный этап KEX-21: verify.sh и независимые очереди |
| [KEX-31: счётчики аудита](kex-31-audit-summary-counts.md) | active | Согласование единиц сводки и страниц для KEX-13 |
| [KEX-34: безопасное разрешение дубликатов](kex-34-safe-duplicate-resolution.md) | active | Проверка группы и содержимого до удаления; блокер KEX-13 |
| [Ошибки статусов API](backlog/api-error-statuses.md) | proposed | Унификация JSON-ошибок согласована |
| [Миграция frontend Tasks #3–#15](frontend-redesign/README.md) | active | Инвентарь, архитектура и проверяемые этапы React+TS+Vite |
| [KEX-12: медиатека и редактор тегов](frontend-redesign/kex-12-library-editor.md) | active | Этап #10: навигация, таблица ID3, обложки, тексты и каталоги |
| [KEX-13: аудит медиатеки](frontend-redesign/kex-13-audit.md) | active | Этап #11: сводка, исправления, цензура и фоновые операции |
| [KEX-29: API подробностей релиза Радара](kex-29-radar-release-detail.md) | active | Реализация сохранённого треклиста для KEX-14 |
| [KEX-30: Удержание PathSandbox](kex-30-sandbox-lifetime.md) | active | Жизненный цикл дескриптора корня для safefs и mediaexec |
| [KEX-10: Загрузчик (/app/downloads)](frontend-redesign/kex-10-downloader.md) | active | Этап #8: формы, pre-flight, очередь, источники, импорт, redownload |
| [KEX-11: SoundCloud (/app/soundcloud)](frontend-redesign/kex-11-soundcloud.md) | active | Этап #9: поиск, подробности, очередь, защита от дублей |
| [Загрузка .torrent](backlog/torrent-upload.md) | proposed | Согласовано: `501` в `ErrorResponse` |
| [Этапы CI/CD](backlog/ci-cd.md) | proposed | План canary-выпуска |
| [Прямой источник Яндекс Музыки](backlog/source-transports.md) | proposed | Исключение AGENTS.md §2.4 согласовано |
| [Мобильный интерфейс](backlog/mobile.md) | proposed | Критерии MOB-01…MOB-04 |
| [Пилот цензуры](backlog/censorship-pilot.md) | proposed | Выборка 200 треков |
| [Эксплуатационная приёмка](backlog/external-acceptance.md) | proposed | Navidrome, WCAG, масштаб |

Завершённую задачу после фиксации, проверки и принятия результата удалите из `docs/plans/` и активного реестра; история завершённых задач сохраняется в Git.
