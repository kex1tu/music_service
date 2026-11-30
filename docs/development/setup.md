# Локальная разработка

Установите Go версии из [go.mod](../../go.mod), yt-dlp и ffmpeg/ffprobe. Скопируйте `.env.example` в `.env` и задайте отдельные пути для тестовой медиатеки и базы. Для получения bcrypt-хэша используйте `go run ./cmd/passwordhash`.

```sh
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/music-manager cmd/server/main.go
./bin/music-manager
```

[Конфигурация](../operations/configuration.md) · [Тесты](testing.md)
