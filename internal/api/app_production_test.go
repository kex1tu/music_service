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
	t.Setenv("FRONTEND_PRIMARY", "react")
	router, _ := setupTestRouter(t)

	for _, route := range []string{
		"/",
		"/downloads",
		"/library/staging",
		"/radar/releases/2",
		"/audit/paths",
		"/soundcloud/details",
		"/account",
		"/app/library",
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, route, nil)
		request.Header.Set("Accept", "text/html")
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `id="root"`) {
			t.Fatalf("%s: status=%d body=%q", route, response.Code, response.Body.String())
		}
		if got := response.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("%s: cache=%q", route, got)
		}
		if route == "/downloads" && response.Header().Get("Vary") != "Accept" {
			t.Fatalf("downloads page must vary by Accept, got %q", response.Header().Get("Vary"))
		}
	}

	legacyHandoff := httptest.NewRecorder()
	handoffRequest := httptest.NewRequest(http.MethodGet, "/?tagEditorJob=all", nil)
	handoffRequest.Header.Set("Accept", "text/html")
	router.ServeHTTP(legacyHandoff, handoffRequest)
	if legacyHandoff.Code != http.StatusOK || !strings.Contains(legacyHandoff.Body.String(), "downloaderComponent()") {
		t.Fatalf("legacy tag-editor handoff status=%d body=%q", legacyHandoff.Code, legacyHandoff.Body.String())
	}

	legacy := httptest.NewRecorder()
	router.ServeHTTP(legacy, httptest.NewRequest(http.MethodGet, "/legacy/", nil))
	if legacy.Code != http.StatusOK || !strings.Contains(legacy.Body.String(), "downloaderComponent()") {
		t.Fatalf("legacy status=%d body=%q", legacy.Code, legacy.Body.String())
	}

	legacyRedirect := httptest.NewRecorder()
	router.ServeHTTP(legacyRedirect, httptest.NewRequest(http.MethodGet, "/legacy", nil))
	if legacyRedirect.Code != http.StatusPermanentRedirect || legacyRedirect.Header().Get("Location") != "/legacy/" {
		t.Fatalf("legacy redirect status=%d location=%q", legacyRedirect.Code, legacyRedirect.Header().Get("Location"))
	}
	queryRedirect := httptest.NewRecorder()
	router.ServeHTTP(queryRedirect, httptest.NewRequest(http.MethodGet, "/legacy?code=oauth-code", nil))
	if queryRedirect.Code != http.StatusPermanentRedirect || queryRedirect.Header().Get("Location") != "/legacy/?code=oauth-code" {
		t.Fatalf("legacy query redirect status=%d location=%q", queryRedirect.Code, queryRedirect.Header().Get("Location"))
	}

	for _, route := range []string{"/assets/missing.js", "/app/assets/missing.js"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s: missing asset status=%d", route, response.Code)
		}
	}

	apiUnknown := httptest.NewRecorder()
	router.ServeHTTP(apiUnknown, httptest.NewRequest(http.MethodGet, "/api/not-found", nil))
	if apiUnknown.Code != http.StatusNotFound || strings.Contains(apiUnknown.Body.String(), `id="root"`) {
		t.Fatalf("unknown API route status=%d body=%q", apiUnknown.Code, apiUnknown.Body.String())
	}

	// The same GET path is the React page for browser navigation and the
	// existing JSON queue endpoint for fetch clients.
	apiRequest := httptest.NewRequest(http.MethodGet, "/downloads", nil)
	apiRequest.Header.Set("Accept", "application/json")
	apiRequest.AddCookie(getAuthCookie(t, router))
	apiResponse := httptest.NewRecorder()
	router.ServeHTTP(apiResponse, apiRequest)
	if apiResponse.Code != http.StatusOK || !strings.Contains(apiResponse.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("downloads API status=%d type=%q body=%q", apiResponse.Code, apiResponse.Header().Get("Content-Type"), apiResponse.Body.String())
	}
	if apiResponse.Header().Get("Vary") != "Accept" {
		t.Fatalf("downloads API must vary by Accept, got %q", apiResponse.Header().Get("Vary"))
	}

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != http.StatusOK || health.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("health status=%d type=%q", health.Code, health.Header().Get("Content-Type"))
	}
	if err := web.ValidateAppAssets(web.AppAssets()); err != nil {
		t.Fatal(err)
	}
}

func TestProductionFrontendRollback(t *testing.T) {
	t.Setenv("FRONTEND_PRIMARY", "legacy")
	router, _ := setupTestRouter(t)

	root := httptest.NewRecorder()
	router.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/", nil))
	if root.Code != http.StatusOK || !strings.Contains(root.Body.String(), "downloaderComponent()") {
		t.Fatalf("rollback root status=%d body=%q", root.Code, root.Body.String())
	}

	legacy := httptest.NewRecorder()
	router.ServeHTTP(legacy, httptest.NewRequest(http.MethodGet, "/legacy/", nil))
	if legacy.Code != http.StatusOK || !strings.Contains(legacy.Body.String(), "downloaderComponent()") {
		t.Fatalf("legacy route status=%d body=%q", legacy.Code, legacy.Body.String())
	}

	reactAlias := httptest.NewRecorder()
	router.ServeHTTP(reactAlias, httptest.NewRequest(http.MethodGet, "/app/library", nil))
	if reactAlias.Code != http.StatusOK || !strings.Contains(reactAlias.Body.String(), `id="root"`) {
		t.Fatalf("React compatibility route status=%d body=%q", reactAlias.Code, reactAlias.Body.String())
	}

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != http.StatusOK || health.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("health after rollback status=%d type=%q", health.Code, health.Header().Get("Content-Type"))
	}
}
