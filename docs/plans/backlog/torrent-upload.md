# Исправление заглушки multipart-загрузки .torrent

- **Цель и затронутые ID:** `DL-01`, `SYS-02`, `API-01`.
- **Согласованное решение владельца (Вариант 1):** загрузка `.torrent` пока не планируется; заменить текущую заглушку `400 {"status":"error",...}` на статус отключённой функции (`501 Not Implemented` / `503 Service Unavailable`) в стандартном формате `ErrorResponse`.
- **Существенные границы:**
  - Входит: замена ответа `Module.UploadTorrent` на `501 Not Implemented` (`httputil.RespondError` → `ErrorResponse`), удаление нестандартной схемы `TorrentStubErrorResponse` из OpenAPI и обновление `docs/api/openapi/paths/downloads-1.yaml`, `docs/api/divergences.md` и `internal/api/contract_group1_test.go`.
  - Исключено: реализация поддержки `aria2c` и изменение остальных маршрутов загрузчика.
- **Области изменений:** `internal/features/downloader/`, `internal/api/`, `docs/api/openapi/paths/downloads-1.yaml`, `docs/api/openapi/schemas/`, `docs/api/divergences.md`.
- **Воспроизведение и результаты (на базе `2220e82`):**
  - Фактически: `Module.UploadTorrent` принимает multipart-файл `.torrent`, затем всегда возвращает `400` со схемой `TorrentStubErrorResponse` (`status`, `message`).
  - Ожидается: при валидном `.torrent` — `501 Not Implemented` в стандартном формате `ErrorResponse` (ошибки невалидной формы/файла по-прежнему `400 ErrorResponse`).
- **Критерии приёмки:**
  1. Через `NewRouter` проверена отправка валидного `.torrent` (`501 ErrorResponse`), не-.torrent файла (`400`), превышения лимита 10 МБ (`400`) и отсутствующего поля `file` (`400`).
  2. Обновлены `docs/api/openapi/` и `internal/api/contract_*_test.go`, пройдены `TestOpenAPIRoutes`, `go test -v ./...`, `-race` для `downloader` и сборка.
