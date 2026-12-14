# Установка

На целевом Linux установите автономный yt-dlp и ffmpeg с ffprobe и libmp3lame. Для полного режима YouTube проверьте наличие EJS и поддерживаемого JS-движка. Для необязательного акустического распознавания может потребоваться songrec. Torrent transport не реализован.

Подготовьте каталоги медиатеки, временных файлов и локальной SQLite. Проверьте права пользователя службы, настройте окружение, затем используйте штатный процесс деплоя.

Для альтернативной контейнерной установки используется один production image с Go binary и embedded React: [Docker Compose](docker.md). Runtime image включает FFmpeg/ffprobe, yt-dlp и Deno; Node.js, pnpm и Go toolchain остаются только в build stages. `aria2c` не включён, поскольку активного вызова torrent transport в текущем коде нет; `songrec` остаётся необязательной интеграцией и не входит в базовый image.

[Конфигурация](configuration.md) · [Деплой](deployment.md) · [Docker Compose](docker.md) · [Unit systemd](../../music-manager.service)
