package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestAppHandler(t *testing.T) {
	app := appHandler(fstest.MapFS{
		"index.html":           &fstest.MapFile{Data: []byte("<div id=\"root\"></div>")},
		"assets/app-abc123.js": &fstest.MapFile{Data: []byte("const app = true")},
	})
	cases := []struct {
		path        string
		status      int
		cache       string
		contentType string
	}{
		{"/", 200, "no-cache", "text/html; charset=utf-8"},
		{"/downloads", 200, "no-cache", "text/html; charset=utf-8"},
		{"/app/", 200, "no-cache", "text/html; charset=utf-8"},
		{"/app/example", 200, "no-cache", "text/html; charset=utf-8"},
		{"/assets/app-abc123.js", 200, "public, max-age=31536000, immutable", "text/javascript; charset=utf-8"},
		{"/app/assets/app-abc123.js", 200, "public, max-age=31536000, immutable", "text/javascript; charset=utf-8"},
		{"/assets/missing.js", 404, "", ""},
		{"/app/assets/missing.js", 404, "", ""},
		{"/app/missing.js", 404, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			response := httptest.NewRecorder()
			app.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status %d, want %d", response.Code, tc.status)
			}
			if got := response.Header().Get("Cache-Control"); got != tc.cache {
				t.Fatalf("cache %q, want %q", got, tc.cache)
			}
			if tc.contentType != "" && response.Header().Get("Content-Type") != tc.contentType {
				t.Fatalf("content type %q", response.Header().Get("Content-Type"))
			}
		})
	}
}
