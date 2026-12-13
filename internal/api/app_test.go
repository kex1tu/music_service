package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestAppHandler(t *testing.T) {
	app := appHandler(fstest.MapFS{
		"index.html":                 &fstest.MapFile{Data: []byte("<div id=\"root\"></div>")},
		"music-assets/app-abc123.js": &fstest.MapFile{Data: []byte("const app = true")},
		"music-assets/app.css":       &fstest.MapFile{Data: []byte("body {}")},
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
		{"/music-assets/app-abc123.js", 200, "public, max-age=31536000, immutable", "text/javascript; charset=utf-8"},
		{"/app/music-assets/app-abc123.js", 200, "public, max-age=31536000, immutable", "text/javascript; charset=utf-8"},
		{"/music-assets/missing.js", 404, "", ""},
		{"/app/music-assets/missing.js", 404, "", ""},
		{"/app/missing.js", 404, "", ""},
		{"/music-assets/app.css", 200, "public, max-age=31536000, immutable", "text/css; charset=utf-8"},
		{"/music-assets", 404, "", ""},
		{"/music-assets/", 404, "", ""},
		{"/music-assets/missing", 404, "", ""},
		{"/assets", 404, "", ""},
		{"/assets/old.js", 404, "", ""},
		{"/app/assets/old", 404, "", ""},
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
			head := httptest.NewRecorder()
			app.ServeHTTP(head, httptest.NewRequest(http.MethodHead, tc.path, nil))
			if head.Code != tc.status {
				t.Fatalf("HEAD status %d, want %d", head.Code, tc.status)
			}
			if tc.status == http.StatusOK && head.Body.Len() != 0 {
				t.Fatal("successful HEAD returned a body")
			}
		})
	}
}
