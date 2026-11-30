# Метрики исходного аудио в очереди

- **Статус:** `active` (изменения вынесены в отдельное рабочее дерево `../mm-source-quality` на ветке `feat/source-quality` от `develop`; не синхронизированы с OpenAPI-схемой `ResolvedTrack` и не интегрированы в `develop`).
- **Цель и затронутые ID:** `DL-02`, `DL-05`, `DL-07`.
- **Существенные границы:** перенос чтения параметров исходного аудиопотока (`ffprobe`) и замера spectral rolloff (`ffmpeg`) в `downloadmedia` с показом в очереди; без изменения целевого транскодирования MP3 320 kbps CBR / 44.1 кГц.

## Фактическая реализация (в рабочем дереве)

- Добавлен общий анализ исходного аудио в `internal/services/downloadmedia/quality.go` (`AnalyzeSourceAudio`) и модульные тесты `internal/services/downloadmedia/quality_test.go`.
- В `internal/services/resolver/resolver.go` структура `AudioQualityTelemetry` (`audio_quality`) заменена на `SourceAudioMetrics` (`source_audio`: `source_codec`, `source_bitrate`, `spectral_rolloff_hz`); оба загрузчика (`internal/services/downloader/pipeline.go`, `internal/features/downloader/media_processing.go` и др.) переведены на `downloadmedia.AnalyzeSourceAudio`; удалён `internal/services/downloader/media_processor_test.go`, добавлен `internal/features/downloader/audio_quality_test.go`.
- Обновлён шаблон `web/templates/components/downloader_queue.html` (вывод кодека, битрейта, rolloff и fallback «Исходник: нет данных»).

## Оставшаяся приёмка и интеграция

1. Выделить только файлы этой задачи в отдельную ветку/worktree от актуальной `develop`.
2. **Интеграционное согласование:** замена поля `audio_quality` на `source_audio` в `ResolvedTrack` меняет HTTP-контракт — при интеграции обновить [`ResolvedTrack.yaml`](../../api/openapi/schemas/ResolvedTrack.yaml), `internal/api/contract_*_test.go` при необходимости и проверить [описание загрузок](../../api/downloads.md) / [руководство](../../user/downloads.md).
3. По матрице `testing.md` прогнать `go test -v ./...`, `-race` для `downloader`/`downloadmedia`, `go test -v ./web/...`, `TestOpenAPIRoutes`, контрактные тесты API, статическую сборку `bin/music-manager` и браузерную проверку `downloader_queue.html` (MP3 160 кбит/с и отсутствующий исходник; ПК 1920×1080 и мобильные ширины 360, 390, 412, 430 CSS px).
4. Оформить PR в `develop`.

[Исторический контекст (`f99429a`)](https://github.com/kex1tu/music_service/blob/f99429aee15d69a6ad43ba4098b2922dc7ffdab5/PROGRESS.md)
