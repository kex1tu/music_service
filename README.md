# Music Downloader & Tag Manager

Персональный веб-сервис для загрузки музыки, редактирования тегов и ведения файловой медиатеки. Встроены плеер, аудит библиотеки и радар релизов.

Для запуска нужны Linux, версия Go из [go.mod](go.mod), yt-dlp и ffmpeg. Скопируйте [.env.example](.env.example) в `.env`, настройте каталоги и данные администратора, затем соберите и запустите сервис.

```sh
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/music-manager cmd/server/main.go
./bin/music-manager
```

Дополнительный способ запуска — [Docker Compose](docs/operations/docker.md); он не заменяет действующий systemd/manual deployment.

[Документация](docs/README.md) · [Запуск для разработки](docs/development/setup.md) · [Правила проекта](AGENTS.md)
