# Проверки проекта

```sh
go test -v ./...
go test -race ./...
CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/music-manager cmd/server/main.go
```

Тесты используют временные каталоги, изолированную SQLite и заглушки HTTP. Проверки безопасности путей, ID3 и целостности индекса запускайте и целевыми наборами при изменении соответствующих областей. Браузерные сценарии описаны в [инструкции](../../scripts/playwright/README.md).

Документация проверяется через `go test ./internal/doccheck ./internal/api -run "TestDocumentation|TestOpenAPI"`.
