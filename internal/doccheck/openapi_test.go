package doccheck

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCheckOpenAPI_RejectsRouteOnlyAndMissingResponses(t *testing.T) {
	writeSpec := func(t *testing.T, pathBlock string) string {
		t.Helper()
		dir := t.TempDir()
		specDir := filepath.Join(dir, "docs", "api", "openapi")
		if err := os.MkdirAll(specDir, 0755); err != nil {
			t.Fatal(err)
		}
		spec := "openapi: 3.0.3\ninfo:\n  title: Test\n  version: 1.0.0\npaths:\n" + pathBlock
		if err := os.WriteFile(filepath.Join(specDir, "openapi.yaml"), []byte(spec), 0644); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	routerWithPing := func() chi.Router {
		r := chi.NewRouter()
		r.Get("/api/ping", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		return r
	}

	t.Run("rejects route-only extension", func(t *testing.T) {
		root := writeSpec(t, `  /api/ping:
    get:
      x-contract-status: route-only
      responses:
        '200':
          description: ok
`)
		err := CheckOpenAPI(root, routerWithPing())
		if err == nil || !strings.Contains(err.Error(), "route-only: GET /api/ping") {
			t.Fatalf("expected route-only error, got %v", err)
		}
	})

	t.Run("rejects operation without responses", func(t *testing.T) {
		root := writeSpec(t, `  /api/ping:
    get:
      responses: {}
`)
		err := CheckOpenAPI(root, routerWithPing())
		if err == nil || (!strings.Contains(err.Error(), "missing responses: GET /api/ping") && !strings.Contains(err.Error(), "responses object MUST contain at least one response code")) {
			t.Fatalf("expected missing responses error, got %v", err)
		}
	})

	t.Run("accepts verified operation with response", func(t *testing.T) {
		root := writeSpec(t, `  /api/ping:
    get:
      responses:
        '200':
          description: ok
`)
		if err := CheckOpenAPI(root, routerWithPing()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
