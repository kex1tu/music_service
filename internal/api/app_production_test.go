//go:build production

package api

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"music-manager/web"
)

func TestProductionAppRoutes(t *testing.T) {
	// An old deployment environment value must not restore the retired UI.
	t.Setenv("FRONTEND_PRIMARY", "legacy")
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

	for _, route := range []string{"/legacy", "/legacy/", "/legacy/anything", "/static/js/player.js"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s: status=%d, want 404", route, response.Code)
		}
	}
	for _, tc := range []struct{ query, target string }{
		{"all", "/library/staging?all=1"},
		{"job-42", "/library/staging?job=job-42"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?tagEditorJob="+tc.query, nil))
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != tc.target {
			t.Fatalf("handoff %q: status=%d target=%q", tc.query, response.Code, response.Header().Get("Location"))
		}
	}

	for _, route := range []string{"/music-assets", "/music-assets/", "/music-assets/missing.js", "/music-assets/missing", "/app/music-assets/missing.js", "/assets", "/assets/old.js", "/app/assets/old"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s: missing asset status=%d", route, response.Code)
		}
	}

	// Verify the actual embedded build, not only synthetic handler fixtures.
	root := httptest.NewRecorder()
	router.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/", nil))
	for _, asset := range []struct{ ext, mime string }{{"js", "text/javascript"}, {"css", "text/css"}} {
		reference := regexp.MustCompile(`/music-assets/[^" ]+\.` + asset.ext).FindString(root.Body.String())
		if reference == "" {
			t.Fatalf("missing embedded %s reference", asset.ext)
		}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, reference, nil))
			if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), asset.mime) || response.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
				t.Fatalf("%s %s: status=%d type=%q cache=%q", method, reference, response.Code, response.Header().Get("Content-Type"), response.Header().Get("Cache-Control"))
			}
			if (method == http.MethodHead && response.Body.Len() != 0) || (method == http.MethodGet && response.Body.Len() == 0) {
				t.Fatalf("%s %s: unexpected response body length %d", method, reference, response.Body.Len())
			}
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
