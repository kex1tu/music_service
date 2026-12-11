# KEX-50 — FFmpeg в GitHub Actions

Статус: active. План утверждён владельцем 2026-12-12. [Linear KEX-50](https://linear.app/kex1tu/issue/KEX-50/ci-ocenit-runner-image-s-ffmpeg-i-kesh-staticheskoj-sborki) · [KEX-49](https://linear.app/kex1tu/issue/KEX-49/ci-keshirovanie-playwright-chromium-i-pinned-tools-proverka-ffmpeg).

## Цель и границы

Убрать повторную установку FFmpeg из Go backend и трёх Go Race shard, сохранив полный набор тестов и fail-closed CI gate. Production, Go-код, тесты, Docker и deployment не меняются.

## Исходное состояние и подтверждённая причина

В develop 90a3cf50 composite action .github/actions/ci-setup/action.yml выполняет apt-get update и apt-get install ffmpeg, если ffmpeg или ffprobe отсутствуют. Все четыре job (backend и три Race shard) работают на отдельных ephemeral runners и повторяют установку.

Успешный CI [#48882395528](https://github.com/kex1tu/music_service/actions/runs/48882395528) на одном SHA показал:

| Job | FFmpeg setup |
| --- | ---: |
| Go tests | 17,3 с |
| Go Race shard 0 | 14,1 с |
| Go Race shard 1 | 721,6 с |
| Go Race shard 2 | 26,4 с |

В shard 1 apt-get скачал 66,4 MB за 11 мин 51 с со средней скоростью 93,4 KB/s. Установка запрашивала 82 package archives и добавляла 174 MB на диск. Самые длинные паузы пришлись на загрузки libflite1 (13,5 MB), libavcodec62 (10,2 MB) и libavfilter11 (5,1 MB). Значит, аномальная задержка вызвана непредсказуемой скоростью Ubuntu package mirror, а не Go-тестами.

FFmpeg действительно нужен backend и Race shard tests: internal/id3/audio_probe_test.go, internal/core/mediaexec/command_test.go, internal/services/downloadmedia/*_test.go, internal/features/downloader/audio_quality_test.go, internal/features/audit/censorship_audio_test.go. Проверяются ffmpeg, ffprobe, lavfi, aevalsrc, libmp3lame и aspectralstats. Убирать FFmpeg из этих jobs нельзя.

## Оценка runner images

Официальные inventories GitHub-hosted Ubuntu 26.04, 24.04 и 22.04 не перечисляют FFmpeg. На реально использованном Ubuntu 26.04 это подтверждено непосредственно CI: оба бинарника отсутствуют. actions/runner-images не содержит шага установки FFmpeg для этих образов.

Custom images доступны только на Larger Runners, а Larger Runners предназначены для GitHub Team / Enterprise Cloud организаций и enterprise. Репозиторий kex1tu/music_service принадлежит personal account (owner.type=User), поэтому ради одной утилиты переход на custom image не оправдан и в текущей конфигурации не является доступным путём.

## Выбранная статическая сборка

Используется только как CI-инструмент, не как production dependency:

- Источник: [FFmpeg-Builds, сохранённый monthly release](https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/tag/autobuild-2026-11-30-12-45).
- Build ID: n8.1.3-1018-g945159fc5b.
- Variant: Linux x86_64, LGPL, static.
- Archive size: 56,481,012 bytes.
- Immutable asset URL: [ffmpeg-n8.1.3-1018-g945159fc5b-linux64-lgpl-8.1.tar.xz](https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/autobuild-2026-11-30-12-45/ffmpeg-n8.1.3-1018-g945159fc5b-linux64-lgpl-8.1.tar.xz).
- SHA-256 (GitHub Release API): 254dbd9798cfd2248168239121a3385f06c6d41919051ebe11a5317c2ac2af5e.

Upstream README сообщает, что Linux builds являются static и рассчитаны на glibc 2.28+. Это означает статически включённые FFmpeg/codec libraries, но не полностью static ELF: бинарники используют базовые системные glibc runtime libraries. CI разрешает только базовые glibc/runtime libraries и блокирует любые дополнительные динамические зависимости. LGPL variant исключает GPL-only библиотеки; scripts.d/50-libmp3lame.sh собирает LAME с --disable-shared --enable-static и включает --enable-libmp3lame. build.sh вкладывает COPYING.LGPLv3 в архив как LICENSE.txt.

Ежедневные сборки upstream хранит 14 дней; последний build месяца — два года. Поэтому ежедневный FFmpeg 8.1.4 candidate отклонён, выбран monthly release 2026-11-30. Плавающий latest не используется.

## Архитектура кеша

1. Ранний job prepare восстанавливает или скачивает архив, проверяет SHA-256, распаковывает его и выполняет smoke checks. Он сохраняет архив через actions/cache@v4.
2. Backend и каждый Go Race shard зависят от prepare, восстанавливают тот же cache key и повторно проверяют SHA-256 перед распаковкой.
3. Cache key включает OS, architecture, build ID и SHA-256. Restore fallback отсутствует.
4. Каждый job проверяет точный build ID ffmpeg/ffprobe, наличие LGPL notice, статическую линковку, libmp3lame, aspectralstats, а также функциональные сценарии lavfi, aevalsrc, MP3 encode и ffprobe.
5. Каталог бинарников добавляется в PATH только после успешных проверок.

Общий каталог между jobs не используется: каждый runner изолирован. Архив кешируется, а не распакованный бинарник, поэтому каждый consumer повторно проверяет исходный SHA-256. При повреждении cache, несовпадении digest или smoke-test failure job завершается fail-closed. Автоматического apt fallback нет: он снова вводил бы плавающую версию и непредсказуемые десятки системных пакетов.

## Реализация и откат

Изменяются только .github/actions/ci-setup/action.yml, .github/workflows/verify.yml и документация плана. prepare прогревает кеш; backend и три Race shard используют его. Timeout prepare увеличен для холодного первичного download.

Откат: revert KEX-50 PR возвращает прежний apt-get setup; production/runtime и серверы не затрагиваются. Кеш является отдельным GitHub Actions cache entry и не требует миграции данных.

## Проверки и приёмка

- [ ] actionlint и YAML workflow проходят.
- [ ] Cold cache: pinned archive скачивается, digest проверяется, smoke checks проходят, cache сохраняется.
- [ ] Warm cache: prepare и все потребители восстанавливают один и тот же ключ; повторный download отсутствует.
- [ ] Повреждённый архив или неверный SHA блокирует job до исполнения бинарников.
- [ ] Backend и все три Go Race shard проходят с тем же полным набором тестов.
- [ ] Полный обязательный CI проходит, gate и required check не меняются.
- [ ] Получены повторные сопоставимые timings; отдельно показаны cache hit/miss, setup wall-clock и runner-minutes.
- [ ] Проведено независимое read-only ревью; P1/P2 замечания закрыты или согласованы.
- [ ] Merge выполняется только после отдельного разрешения владельца.
