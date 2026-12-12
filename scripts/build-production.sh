#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend typecheck
pnpm --dir frontend lint
pnpm --dir frontend test
pnpm --dir frontend build
go run ./cmd/verify-frontend
go test -tags production ./internal/api ./web -run 'TestProductionAppRoutes|TestValidateAppAssets|TestAppHandler'
mkdir -p bin
CGO_ENABLED=0 go build -tags production -ldflags="-s -w" -o bin/music-manager ./cmd/server
scripts/smoke-production-binary.sh "$ROOT_DIR/bin/music-manager"
