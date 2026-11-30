# Решение и исправление multipart-загрузки .torrent

- **Цель и затронутые ID:** `DL-01`, `SYS-02`, `API-01`.
- **Существенные границы:**
  - Входит: решение о поддержке или отключении `POST /downloads/torrent`, приведение HTTP-ответа и тела ошибки к стандартному контракту (`ErrorResponse` либо создание задачи загрузки при включённом `aria2c`).
  - Исключено: изменение остальных маршрутов загрузчика и унификация `http.Error` в других пакетах.
- **Области изменений:** `internal/features/downloader/`, `internal/services/downloader/`, `docs/api/openapi/paths/downloads-1.yaml`, `docs/api/openapi/schemas/`, `docs/api/divergences.md`.
- **Открытый вопрос к владельцу:** реализовывать ли полноценную обработку `.torrent` через `aria2c` (`SYS-02`) в `DownloaderModule`, либо закрепить отключение функции с предложением статуса `501 Not Implemented` / `503 Service Unavailable` в формате `ErrorResponse` вместо `400 {"status":"error","message":"..."}`.
- **Воспроизведение и результаты (на базе `2220e82`):**
  - Фактически: `Module.UploadTorrent` принимает multipart-файл `.torrent`, затем всегда возвращает `400` со схемой `TorrentStubErrorResponse` (`status`, `message`).
  - Ожидается: либо постановка задачи загрузки по `.torrent` при доступном `aria2c`, либо предсказуемый HTTP-статус отключённой возможности в едином формате `ErrorResponse`.
- **Критерии приёмки:**
  1. Через `NewRouter` проверена отправка валидного `.torrent`, не-.torrent файла, превышения лимита 10 МБ и отсутствующего поля `file`.
  2. Обновлены `docs/api/openapi/` и `internal/api/contract_*_test.go`, пройдены `TestOpenAPIRoutes`, `go test -v ./...`, `-race` для `downloader` и сборка.
