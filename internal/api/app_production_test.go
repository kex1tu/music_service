//go:build production

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"music-manager/web"
)

func TestProductionAppRoutes(t *testing.T) {
	router, _ := setupTestRouter(t)
	for _, path := range []string{"/app/", "/app/example"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `id="root"`) {
			t.Fatalf("%s: status=%d body=%q", path, response.Code, response.Body.String())
		}
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/app/assets/missing.js", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing asset status=%d", response.Code)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("health status=%d type=%q", response.Code, response.Header().Get("Content-Type"))
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "downloaderComponent()") {
		t.Fatalf("legacy status=%d", response.Code)
	}
	if err := web.ValidateAppAssets(web.AppAssets()); err != nil {
		t.Fatal(err)
	}
}
