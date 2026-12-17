package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/features/accounts"
	"music-manager/internal/features/audit"
	"music-manager/internal/features/downloader"
	"music-manager/internal/features/filemanager"
	featureLyrics "music-manager/internal/features/lyrics"
	"music-manager/internal/features/radar"
	"music-manager/internal/features/tageditor"
)

func setupTestRouter(t *testing.T) (http.Handler, *config.Config) {
	t.Helper()
	it := setupIntegrationServerWithPassword(t, "admin_pass")
	return it.router, it.cfg
}

func TestRouter_HealthAndIndex(t *testing.T) {
	router, _ := setupTestRouter(t)

	// 1. Health check
	req := httptest.NewRequest("GET", "/api/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	// Non-production builds have no embedded frontend and must not serve Legacy.
	req2 := httptest.NewRequest("GET", "/", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotFound {
		t.Errorf("expected status 404 for index without assets, got %d", rec2.Code)
	}
}

func TestRouter_AuthFlow(t *testing.T) {
	router, _ := setupTestRouter(t)

	// 1. Unauthorized access to /downloads/queue/summary
	req := httptest.NewRequest("GET", "/downloads/queue/summary", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}

	// 2. Login
	loginBody, _ := json.Marshal(map[string]string{
		"email":    "admin@example.test",
		"password": "admin_pass",
	})
	reqLogin := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(loginBody))
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	router.ServeHTTP(recLogin, reqLogin)

	if recLogin.Code != http.StatusOK {
		t.Fatalf("expected login 200, got %d: %s", recLogin.Code, recLogin.Body.String())
	}

	cookie := recLogin.Result().Cookies()
	if len(cookie) == 0 || cookie[0].Name != auth.CookieName {
		t.Fatalf("expected session cookie in response")
	}

	// 3. Authorized access with session cookie
	reqAuth := httptest.NewRequest("GET", "/downloads/queue/summary", nil)
	reqAuth.AddCookie(cookie[0])
	recAuth := httptest.NewRecorder()
	router.ServeHTTP(recAuth, reqAuth)

	if recAuth.Code != http.StatusOK {
		t.Errorf("expected status 200 for authenticated request, got %d", recAuth.Code)
	}
}

func getAuthCookie(t *testing.T, router http.Handler) *http.Cookie {
	loginBody, _ := json.Marshal(map[string]string{
		"email":    "admin@example.test",
		"password": "admin_pass",
	})
	reqLogin := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(loginBody))
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	router.ServeHTTP(recLogin, reqLogin)

	if recLogin.Code != http.StatusOK {
		t.Fatalf("expected login 200, got %d", recLogin.Code)
	}
	cookies := recLogin.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie")
	}
	return cookies[0]
}

func TestRouter_DiscographyEndpoint(t *testing.T) {
	router, _ := setupTestRouter(t)
	authCookie := getAuthCookie(t, router)

	// 1. Unauthorized
	reqUnauth := httptest.NewRequest("GET", "/downloads/discography?url=https://www.deezer.com/artist/123", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 unauthorized, got %d", recUnauth.Code)
	}

	// 2. Missing url param
	reqNoURL := httptest.NewRequest("GET", "/downloads/discography", nil)
	reqNoURL.AddCookie(authCookie)
	recNoURL := httptest.NewRecorder()
	router.ServeHTTP(recNoURL, reqNoURL)
	if recNoURL.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing url, got %d", recNoURL.Code)
	}

	// 3. Invalid non-Deezer url
	reqBadURL := httptest.NewRequest("GET", "/downloads/discography?url=https://unknown.com/artist/123", nil)
	reqBadURL.AddCookie(authCookie)
	recBadURL := httptest.NewRecorder()
	router.ServeHTTP(recBadURL, reqBadURL)
	if recBadURL.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for non-Deezer url, got %d", recBadURL.Code)
	}
}

func TestRouter_TorrentEndpoint(t *testing.T) {
	router, _ := setupTestRouter(t)
	authCookie := getAuthCookie(t, router)

	// 1. Unauthorized
	reqUnauth := httptest.NewRequest("POST", "/downloads/torrent", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 unauthorized, got %d", recUnauth.Code)
	}

	// 2. Upload valid .torrent file
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "album.torrent")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("d8:announce12:udp://test.com4:infod6:lengthi12345eee"))
	_ = writer.Close()

	reqUpload := httptest.NewRequest("POST", "/downloads/torrent", body)
	reqUpload.Header.Set("Content-Type", writer.FormDataContentType())
	reqUpload.AddCookie(authCookie)
	recUpload := httptest.NewRecorder()
	router.ServeHTTP(recUpload, reqUpload)

	// Returns 400 with friendly message for now
	if recUpload.Code != http.StatusBadRequest {
		t.Errorf("expected 400 status with message, got %d", recUpload.Code)
	}
	var res map[string]string
	if err := json.NewDecoder(recUpload.Body).Decode(&res); err != nil {
		t.Errorf("expected JSON response, got error: %v", err)
	}
	if res["message"] == "" {
		t.Errorf("expected non-empty message in response")
	}
}

func TestRouter_RecognizeAudioEndpoint(t *testing.T) {
	router, _ := setupTestRouter(t)
	authCookie := getAuthCookie(t, router)

	// 1. Unauthorized
	reqUnauth := httptest.NewRequest("POST", "/tags/recognize-audio", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 unauthorized, got %d", recUnauth.Code)
	}

	// 2. Non-existent file - should safely return { "recognized": false } with 200
	reqPayload, _ := json.Marshal(map[string]string{
		"path": "non_existent_track.mp3",
	})
	reqRecog := httptest.NewRequest("POST", "/tags/recognize-audio", bytes.NewReader(reqPayload))
	reqRecog.Header.Set("Content-Type", "application/json")
	reqRecog.AddCookie(authCookie)
	recRecog := httptest.NewRecorder()
	router.ServeHTTP(recRecog, reqRecog)

	if recRecog.Code != http.StatusOK {
		t.Errorf("expected 200 OK, got %d", recRecog.Code)
	}
	var res map[string]any
	if err := json.NewDecoder(recRecog.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res["recognized"] != false {
		t.Errorf("expected recognized: false, got %v", res["recognized"])
	}
}

func TestRouter_RetryDownloadEndpoint(t *testing.T) {
	router, _ := setupTestRouter(t)
	authCookie := getAuthCookie(t, router)

	// 1. Unauthorized
	reqUnauth := httptest.NewRequest("POST", "/downloads/job-123/retry", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 unauthorized, got %d", recUnauth.Code)
	}

	// 2. Non-existent job
	reqNonExistent := httptest.NewRequest("POST", "/downloads/non-existent-job/retry", nil)
	reqNonExistent.AddCookie(authCookie)
	recNonExistent := httptest.NewRecorder()
	router.ServeHTTP(recNonExistent, reqNonExistent)
	if recNonExistent.Code != http.StatusNotFound {
		t.Errorf("expected 404 for a job that is not visible to this account, got %d", recNonExistent.Code)
	}
}

func TestRouter_MusicBrainzOAuthRoutesRemoved(t *testing.T) {
	cfg := &config.Config{}
	fullRouter := NewRouter(RouterParams{
		Config:            cfg,
		AuthHandler:       accounts.NewAuthHandler(cfg),
		DownloaderModule:  &downloader.Module{},
		AuditModule:       &audit.Module{},
		FileManagerModule: &filemanager.Module{},
		RadarModule:       &radar.Module{},
		TagEditorModule:   &tageditor.Module{},
		LyricsHandler:     &featureLyrics.LyricsHandler{},
	})

	routes := map[string]int{}
	if err := chi.Walk(fullRouter.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+strings.TrimRight(route, "/")]++
		return nil
	}); err != nil {
		t.Fatalf("chi.Walk on full router failed: %v", err)
	}
	for _, endpoint := range []string{
		"GET /api/auth/musicbrainz/callback",
		"GET /api/auth/musicbrainz/login",
		"GET /api/auth/musicbrainz/status",
		"POST /api/auth/musicbrainz/disconnect",
	} {
		if got := routes[endpoint]; got != 0 {
			t.Errorf("expected removed OAuth route %q to be absent, got %d registrations", endpoint, got)
		}
	}
}

func TestAuthRateLimitUsesOnlyConfiguredProxy(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		cfg := &config.Config{}
		if trusted {
			cfg.TrustedProxyIP = netip.MustParseAddr("192.0.2.1")
		}
		router := NewRouter(RouterParams{Config: cfg, AuthHandler: accounts.NewAuthHandler(cfg, &accounts.Repository{})})
		register := func(xff string) int {
			req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader("{}"))
			req.RemoteAddr = "192.0.2.1:5000"
			req.Header.Set("X-Forwarded-For", xff)
			req.Header.Set("X-Real-IP", strings.Split(xff, ",")[0])
			req.Header.Set("True-Client-IP", strings.Split(xff, ",")[0])
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec.Code
		}
		for _, ip := range []string{"192.0.2.2", "192.0.2.3", "192.0.2.4"} {
			if register(ip+", 198.51.100.1") != http.StatusBadRequest {
				t.Fatal("unexpected early limit")
			}
		}
		if register("192.0.2.5, 198.51.100.1") != http.StatusTooManyRequests {
			t.Fatal("trusted client-controlled header")
		}
		want := http.StatusTooManyRequests
		if trusted {
			want = http.StatusBadRequest
		}
		if got := register("198.51.100.2"); got != want {
			t.Errorf("trusted=%t: got %d want %d", trusted, got, want)
		}
	}
}
