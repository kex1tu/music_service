package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/db"
	"music-manager/internal/features/accounts"
	featureAudit "music-manager/internal/features/audit"
	"music-manager/internal/features/downloader"
	featureFileManager "music-manager/internal/features/filemanager"
	featureLyrics "music-manager/internal/features/lyrics"
	featureRadar "music-manager/internal/features/radar"
	featureTagEditor "music-manager/internal/features/tageditor"
	"music-manager/internal/id3"
	"music-manager/internal/services/lyrics"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/radar"
	"music-manager/internal/services/resolver"
	"music-manager/internal/services/scanner"
)

type integrationContext struct {
	server           *httptest.Server
	router           http.Handler
	cfg              *config.Config
	database         *db.DB
	musicSb          *sandbox.PathSandbox
	tmpSb            *sandbox.PathSandbox
	scanner          *scanner.Scanner
	downloader       *downloader.Service
	downloaderModule *downloader.Module
	deezerClient     *resolver.DeezerClient
}

func setupIntegrationServer(t *testing.T) *integrationContext {
	t.Helper()
	return setupIntegrationServerWithPassword(t, "integration_pass")
}

// Keep the feature modules and their library/queue dependencies aligned with
// main. Workers start paused; tests explicitly resume them when media is mocked.
func setupIntegrationServerWithPassword(t *testing.T, password string) *integrationContext {
	t.Helper()
	tempDir := t.TempDir()
	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	_ = os.MkdirAll(musicDir, 0755)
	_ = os.MkdirAll(tmpDir, 0755)

	musicSb, err := sandbox.NewPathSandbox(musicDir)
	if err != nil {
		t.Fatal(err)
	}
	tmpSb, err := sandbox.NewPathSandbox(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	pwHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Host:                   "127.0.0.1",
		Port:                   8010,
		MusicDir:               musicDir,
		TmpDir:                 tmpDir,
		DatabasePath:           filepath.Join(tempDir, "integration.db"),
		SecretKey:              "integration_secret_key_long_enough_123456",
		AdminLogin:             "admin",
		AdminPasswordHash:      pwHash,
		MaxConcurrentDownloads: 2,
	}

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	accountRepo := accounts.NewRepository(database.Conn())
	if _, err := accountRepo.BootstrapAdmin(context.Background(), "admin@example.test", pwHash); err != nil {
		t.Fatalf("bootstrap integration admin: %v", err)
	}

	// Force the test transport even if the host has a Deezer proxy configured.
	deezerClient := resolver.NewDeezerClient(http.DefaultTransport)
	matcher := resolver.NewAudioMatcher("")
	matcher.SetConfig(cfg)
	itunesClient := resolver.NewITunesClient(nil)
	matcher.SetCatalogClients(deezerClient, itunesClient)
	res := resolver.NewSourceResolver(deezerClient, matcher, "")

	orgSvc := organizer.NewService(musicSb, tmpSb)
	lyrSvc := lyrics.NewService(musicSb)
	yandexClient := resolver.NewYandexMusicClient("", "")
	lyrSvc.SetYandexClient(yandexClient)
	scannerSvc := scanner.NewScanner(musicSb, database, deezerClient, tmpSb)
	orgSvc.SetTrackChanger(scannerSvc)

	downSvc := downloader.NewService(downloader.ServiceConfig{
		Repo: downloader.NewRepository(database.Conn()), Resolver: res, Matcher: matcher,
		Lyrics: lyrSvc, TmpSandbox: tmpSb, MusicSandbox: musicSb,
		MaxConcurrent: cfg.MaxConcurrentDownloads,
	})
	downSvc.PauseQueue()
	if err := downSvc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = downSvc.Close() })
	downModule := downloader.NewModule(downSvc, deezerClient)

	mbClient := resolver.NewMusicBrainzClient("")
	agg := resolver.NewDiscographyAggregator(deezerClient, mbClient, itunesClient, database)
	radarSvc := radar.NewService(database, agg, cfg)

	authHandler := accounts.NewAuthHandler(cfg, accountRepo)
	lyrHandler := featureLyrics.NewLyricsHandler(lyrSvc)
	tagRepo := featureTagEditor.NewRepository(database.Conn())
	tagModule := featureTagEditor.NewModule(featureTagEditor.NewService(featureTagEditor.ServiceConfig{
		MusicSandbox: musicSb, TmpSandbox: tmpSb, Repo: tagRepo, TrackIndex: scannerSvc,
		Organizer: orgSvc, Deezer: deezerClient, MusicBrainz: mbClient,
		Shazam: resolver.NewShazamProvider(itunesClient), Lyrics: lyrSvc,
		Enricher: res.Enricher(),
	}))
	tagModule.SetJobOwnerLookup(downSvc)
	censorship, err := featureAudit.NewCensorshipAudit(database.Conn(), musicSb, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	jobStarter := &testDownloaderJobStarter{downSvc: downSvc}
	auditSvc := featureAudit.NewService(featureAudit.ServiceConfig{
		Censorship: censorship, MusicSandbox: musicSb, TmpSandbox: tmpSb,
		Repo: featureAudit.NewRepository(database.Conn()), DB: database.Conn(),
		JobStarter: jobStarter, BackfillStarter: jobStarter, Organizer: orgSvc,
		Scanner: scannerSvc, TrackIndex: scannerSvc, DeletionIndex: scannerSvc,
		Lyrics: lyrSvc, Enricher: res.Enricher(), Deezer: deezerClient, Yandex: yandexClient,
		YTMusic: resolver.NewYouTubeMusicClient(""), ITunes: itunesClient,
	})
	t.Cleanup(func() { _ = auditSvc.Close() })
	radarModule := featureRadar.NewModule(featureRadar.NewService(featureRadar.ServiceConfig{
		Repo: featureRadar.NewRepository(database.Conn()), Scanner: radarSvc,
	}))

	fileManagerRepo := featureFileManager.NewRepository(database.Conn())
	fileManagerSvc := featureFileManager.NewService(featureFileManager.ServiceConfig{
		MusicSandbox:        musicSb,
		TmpSandbox:          tmpSb,
		Repo:                fileManagerRepo,
		Organizer:           &testFileManagerOrganizerAdapter{sb: musicSb, index: scannerSvc},
		LibraryIndex:        scannerSvc,
		Scanner:             &testFileManagerScannerAdapter{scanner: scannerSvc, sb: musicSb},
		RedownloadQueue:     downSvc,
		RedownloadOrganizer: orgSvc,
	})
	fileManagerModule := featureFileManager.NewModule(fileManagerSvc)
	fileManagerModule.SetJobOwnerLookup(downSvc)

	router := NewRouter(RouterParams{
		Config:            cfg,
		AuthHandler:       authHandler,
		Users:             accountRepo,
		DownloaderModule:  downModule,
		TagEditorModule:   tagModule,
		AuditModule:       featureAudit.NewModule(auditSvc),
		FileManagerModule: fileManagerModule,
		LyricsHandler:     lyrHandler,
		RadarModule:       radarModule,
	})

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	return &integrationContext{
		server:           server,
		router:           router,
		cfg:              cfg,
		database:         database,
		musicSb:          musicSb,
		tmpSb:            tmpSb,
		scanner:          scannerSvc,
		downloader:       downSvc,
		downloaderModule: downModule,
		deezerClient:     deezerClient,
	}
}

// Completed media is supplied as a fixture; persistence and queue registration
// still use the production repository and service, with no legacy JobManager.
func seedDownloadJob(t *testing.T, it *integrationContext, job *downloader.Job) {
	t.Helper()
	if err := it.downloader.Repo().SaveJob(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	it.downloader.AddJob(job)
}

func loginForCookie(t *testing.T, serverURL string) *http.Cookie {
	loginPayload, _ := json.Marshal(map[string]string{
		"email":    "admin@example.test",
		"password": "integration_pass",
	})

	resp, err := http.Post(serverURL+"/api/auth/login", "application/json", bytes.NewReader(loginPayload))
	if err != nil {
		t.Fatalf("login request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected login 200, got %d", resp.StatusCode)
	}

	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	t.Fatalf("session cookie not returned in login response")
	return nil
}

// TestIntegration_AuthFlow:
// POST /api/auth/login → cookie → GET /files (200) → POST /api/auth/logout → GET /files (401)
func TestIntegration_AuthFlow(t *testing.T) {
	it := setupIntegrationServer(t)

	// 1. Initial unauthenticated request to /files -> 401
	unauthResp, err := http.Get(it.server.URL + "/files")
	if err != nil {
		t.Fatal(err)
	}
	defer unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401 for unauthenticated request, got %d", unauthResp.StatusCode)
	}

	// 2. Login -> obtain session cookie
	sessionCookie := loginForCookie(t, it.server.URL)

	// 3. Authenticated request with cookie -> 200 OK
	client := it.server.Client()
	req, _ := http.NewRequest("GET", it.server.URL+"/files", nil)
	client.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar.SetCookies(req.URL, []*http.Cookie{sessionCookie})
	authResp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer authResp.Body.Close()
	if authResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 for authenticated request, got %d", authResp.StatusCode)
	}

	// 4. Logout -> invalidates cookie
	logoutReq, _ := http.NewRequest("POST", it.server.URL+"/api/auth/logout", nil)
	logoutResp, err := client.Do(logoutReq)
	if err != nil {
		t.Fatal(err)
	}
	defer logoutResp.Body.Close()
	if logoutResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 for logout, got %d", logoutResp.StatusCode)
	}

	// Check that cookie was expired (Max-Age < 0)
	var expiredCookie *http.Cookie
	for _, c := range logoutResp.Cookies() {
		if c.Name == auth.CookieName {
			expiredCookie = c
			break
		}
	}
	if expiredCookie == nil || expiredCookie.MaxAge >= 0 || expiredCookie.Value != "" || expiredCookie.Path != "/" || !expiredCookie.HttpOnly || expiredCookie.SameSite != http.SameSiteStrictMode || expiredCookie.Secure != sessionCookie.Secure {
		t.Errorf("expected session cookie to be expired in logout response")
	}

	// 5. Subsequent request with expired cookie -> 401
	reqAfter, _ := http.NewRequest("GET", it.server.URL+"/files", nil)
	if len(client.Jar.Cookies(reqAfter.URL)) != 0 {
		t.Fatal("session cookie survived logout")
	}
	afterResp, err := client.Do(reqAfter)
	if err != nil {
		t.Fatal(err)
	}
	defer afterResp.Body.Close()
	if afterResp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401 after logout, got %d", afterResp.StatusCode)
	}

	// Logout clears the cookie, but a copied stateless token remains valid until TTL.
	for _, tc := range []struct {
		query, bearer string
		want          int
	}{
		{"?token=" + sessionCookie.Value, "", http.StatusUnauthorized},
		{"", "invalid", http.StatusUnauthorized},
		{"", sessionCookie.Value, http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodGet, "/files"+tc.query, nil)
		if tc.bearer != "" {
			request.Header.Set("Authorization", "Bearer "+tc.bearer)
		}
		rec := httptest.NewRecorder()
		it.router.ServeHTTP(rec, request)
		if rec.Code != tc.want {
			t.Errorf("got %d, want %d", rec.Code, tc.want)
		}
	}
}

func TestAccessLogOmitsCredentialsAndKeepsQueryForHandler(t *testing.T) {
	var logs bytes.Buffer
	formatter := &pathLogFormatter{middleware.DefaultLogFormatter{Logger: log.New(&logs, "", 0), NoColor: true}}
	token := auth.CreateSessionToken("test-user", t.Name())
	request := httptest.NewRequest(http.MethodGet, "/api/stream?path=track.mp3&token="+token, nil)
	request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	request.Header.Set("Authorization", "Bearer "+token)
	middleware.RequestLogger(formatter)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") != "track.mp3" || !strings.Contains(r.RequestURI, "?") {
			t.Error("lost request parameters")
		}
		w.WriteHeader(http.StatusPartialContent)
	})).ServeHTTP(httptest.NewRecorder(), request)
	if !strings.Contains(logs.String(), "/api/stream") || strings.Contains(logs.String(), "?") || strings.Contains(logs.String(), token) {
		t.Error("access log must include the path without query or session credentials")
	}
}

// TestIntegration_PathTraversalBlocked:
// GET /files?path=../../etc/passwd → 403 Forbidden
func TestIntegration_PathTraversalBlocked(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)

	client := it.server.Client()
	traversalURLs := []string{
		it.server.URL + "/files?path=../../etc/passwd",
		it.server.URL + "/files?path=%2e%2e%2f%2e%2e%2fetc%2fpasswd",
		it.server.URL + "/files?path=..",
	}

	for _, u := range traversalURLs {
		req, _ := http.NewRequest("GET", u, nil)
		req.AddCookie(cookie)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("expected 403 Forbidden for traversal path %s, got %d", u, resp.StatusCode)
		}
	}
}

// TestIntegration_ScanAndList:
// Scan MUSIC_DIR → GET /files?path=... → нашлись все треки
func TestIntegration_ScanAndList(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)

	// Create test album and mp3 on disk
	artistDir := filepath.Join(it.musicSb.Root(), "Integration Band")
	albumDir := filepath.Join(artistDir, "First Album")
	_ = os.MkdirAll(albumDir, 0755)

	mp3Path := filepath.Join(albumDir, "01. Anthem.mp3")
	_ = os.WriteFile(mp3Path, []byte("fake-mp3-audio-payload-for-scanner"), 0644)

	_ = id3.WriteTags(mp3Path, id3.TrackTags{
		Title:       "Integration Anthem",
		Artist:      "Integration Band",
		Album:       "First Album",
		TrackNumber: 1,
		Year:        2024,
	}, nil)

	// Run scanner
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := it.scanner.ScanAll(ctx); err != nil {
		t.Fatalf("scanner.ScanAll failed: %v", err)
	}

	// List indexed directory via HTTP API
	client := it.server.Client()
	req, _ := http.NewRequest("GET", it.server.URL+"/files?path=Integration%20Band%2FFirst%20Album", nil)
	req.AddCookie(cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for search, got %d", resp.StatusCode)
	}

	var listing struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		t.Fatalf("failed to decode search JSON: %v", err)
	}

	if len(listing.Items) == 0 {
		t.Fatalf("expected search results to find 'Integration Anthem', got 0 tracks")
	}

	found := false
	for _, res := range listing.Items {
		if title, ok := res["title"].(string); ok && strings.Contains(title, "Anthem") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected search results to contain 'Anthem', got %+v", listing.Items)
	}
}

// TestIntegration_StreamRange:
// GET /api/tracks/{id}/stream с Range: bytes=0-1023 → 206 Partial Content + ETag
func TestIntegration_StreamRange(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)

	// Create 4096-byte dummy MP3 file on disk
	streamDir := filepath.Join(it.musicSb.Root(), "Stream Test")
	_ = os.MkdirAll(streamDir, 0755)
	mp3Path := filepath.Join(streamDir, "01. StreamTrack.mp3")

	payload := make([]byte, 4096)
	for i := range payload {
		payload[i] = byte(i % 256)
	}
	_ = os.WriteFile(mp3Path, payload, 0644)

	relPath := "Stream Test/01. StreamTrack.mp3"
	_ = id3.WriteTags(mp3Path, id3.TrackTags{
		Title:  "Stream Test Track",
		Artist: "Stream Artist",
		Album:  "Stream Test",
	}, nil)

	if err := it.scanner.IndexFile(mp3Path, relPath); err != nil {
		t.Fatalf("failed to index stream file: %v", err)
	}

	fileBytes, err := os.ReadFile(mp3Path)
	if err != nil {
		t.Fatal(err)
	}

	client := it.server.Client()

	// 1. Full stream request without Range
	fullReq, _ := http.NewRequest("GET", it.server.URL+"/api/stream?path=Stream+Test%2F01.+StreamTrack.mp3", nil)
	fullReq.AddCookie(cookie)
	fullResp, err := client.Do(fullReq)
	if err != nil {
		t.Fatal(err)
	}
	defer fullResp.Body.Close()
	if fullResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for full stream, got %d", fullResp.StatusCode)
	}
	etag := fullResp.Header.Get("ETag")

	// 2. Range request: bytes=0-1023
	rangeReq, _ := http.NewRequest("GET", it.server.URL+"/api/stream?path=Stream+Test%2F01.+StreamTrack.mp3", nil)
	rangeReq.AddCookie(cookie)
	rangeReq.Header.Set("Range", "bytes=0-1023")
	rangeResp, err := client.Do(rangeReq)
	if err != nil {
		t.Fatal(err)
	}
	defer rangeResp.Body.Close()

	if rangeResp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", rangeResp.StatusCode)
	}

	contentRange := rangeResp.Header.Get("Content-Range")
	if !strings.HasPrefix(contentRange, "bytes 0-1023/") {
		t.Errorf("expected Content-Range starting with 'bytes 0-1023/', got %q", contentRange)
	}
	if rangeResp.Header.Get("Accept-Ranges") != "bytes" {
		t.Errorf("expected Accept-Ranges: bytes, got %q", rangeResp.Header.Get("Accept-Ranges"))
	}
	if etag != "" && rangeResp.Header.Get("ETag") != etag {
		t.Errorf("expected matching ETag %q, got %q", etag, rangeResp.Header.Get("ETag"))
	}

	rangeBytes, _ := io.ReadAll(rangeResp.Body)
	if len(rangeBytes) != 1024 {
		t.Errorf("expected exactly 1024 bytes in response body, got %d", len(rangeBytes))
	}
	if !bytes.Equal(rangeBytes, fileBytes[0:1024]) {
		t.Errorf("streamed range bytes do not match expected file slice")
	}
}

// TestIntegration_RadarReconcile:
// Seed radar_releases with status=downloaded / status=in_library / status=new
// Verify GET /api/radar/feed returns only status=new
func TestIntegration_RadarReconcile(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)

	ctx := context.Background()

	// Seed artist
	_, err := it.database.Conn().ExecContext(ctx, `
		INSERT INTO artists (name, clean_name) VALUES ('Integration Radar Artist', 'integration radar artist');
	`)
	if err != nil {
		t.Fatal(err)
	}

	// Seed 3 releases in radar_releases:
	// 1. downloaded (should be excluded)
	// 2. in_library (should be excluded)
	// 3. new (should be included in feed)
	_, err = it.database.Conn().ExecContext(ctx, `
		INSERT INTO radar_releases (artist_name, clean_artist_name, title, clean_title, release_type, source_url, release_date, year, status, is_radar, deezer_id)
		VALUES 
			('Integration Radar Artist', 'integration radar artist', 'Old Downloaded Track', 'old downloaded track', 'single', 'https://deezer.com/1', '2023-01-01', 2023, 'downloaded', 1, 'dz_old_dl'),
			('Integration Radar Artist', 'integration radar artist', 'In Library Track', 'in library track', 'single', 'https://deezer.com/2', '2023-02-01', 2023, 'in_library', 0, 'dz_in_lib'),
			('Integration Radar Artist', 'integration radar artist', 'Fresh New Track', 'fresh new track', 'single', 'https://deezer.com/3', '2024-05-01', 2024, 'new', 1, 'dz_fresh');
	`)
	if err != nil {
		t.Fatal(err)
	}

	client := it.server.Client()
	req, _ := http.NewRequest("GET", it.server.URL+"/api/radar/feed", nil)
	req.AddCookie(cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for radar feed, got %d", resp.StatusCode)
	}

	var feedResp struct {
		Items []struct {
			ID     int64  `json:"id"`
			Title  string `json:"title"`
			Status string `json:"status"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&feedResp); err != nil {
		t.Fatalf("failed to decode radar feed JSON: %v", err)
	}

	if len(feedResp.Items) != 1 {
		t.Fatalf("expected exactly 1 release in radar feed ('Fresh New Track'), got %d", len(feedResp.Items))
	}
	if feedResp.Items[0].Title != "Fresh New Track" {
		t.Errorf("expected 'Fresh New Track', got %q", feedResp.Items[0].Title)
	}
	if feedResp.Items[0].Status != "new" {
		t.Errorf("expected status 'new', got %q", feedResp.Items[0].Status)
	}
}

// TestIntegration_FullDownloadFlow:
// POST /downloads/ → 200 OK with job ID → GET /downloads/{id} polling → verifies job created and tracked
func TestIntegration_FullDownloadFlow(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)

	client := it.server.Client()

	downloadBody, _ := json.Marshal(map[string]string{
		"url":    "https://www.deezer.com/album/302127",
		"source": "deezer",
	})
	postReq, _ := http.NewRequest("POST", it.server.URL+"/downloads/", bytes.NewReader(downloadBody))
	postReq.Header.Set("Content-Type", "application/json")
	postReq.AddCookie(cookie)

	postResp, err := client.Do(postReq)
	if err != nil {
		t.Fatal(err)
	}
	defer postResp.Body.Close()

	if postResp.StatusCode != http.StatusOK && postResp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(postResp.Body)
		t.Fatalf("expected 200 or 202 for download creation, got %d: %s", postResp.StatusCode, string(body))
	}

	var createResp map[string]any
	if err := json.NewDecoder(postResp.Body).Decode(&createResp); err != nil {
		t.Fatalf("failed to decode create download JSON: %v", err)
	}

	jobID, ok := createResp["id"].(string)
	if !ok || jobID == "" {
		t.Fatalf("expected job ID string in response, got %+v", createResp)
	}

	// Poll GET /downloads/{id}
	getReq, _ := http.NewRequest("GET", fmt.Sprintf("%s/downloads/%s", it.server.URL, jobID), nil)
	getReq.AddCookie(cookie)

	getResp, err := client.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for download job status, got %d", getResp.StatusCode)
	}

	var jobSnap map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&jobSnap); err != nil {
		t.Fatalf("failed to decode job status JSON: %v", err)
	}

	if jobSnap["id"] != jobID {
		t.Errorf("expected job ID %q, got %v", jobID, jobSnap["id"])
	}
	status, _ := jobSnap["status"].(string)
	if status == "" {
		t.Errorf("expected non-empty status in job snapshot")
	}
}

type testFileManagerOrganizerAdapter struct {
	sb    *sandbox.PathSandbox
	index organizer.TrackChanger
}

func (a *testFileManagerOrganizerAdapter) RenameFile(oldRel, newRel string) ([]string, error) {
	oldFull, err := a.sb.Resolve(oldRel, false)
	if err != nil {
		return nil, err
	}
	newFull, err := a.sb.Resolve(newRel, false)
	if err != nil {
		return nil, err
	}
	target, err := organizer.MoveIndexedTrack(context.Background(), a.index, oldFull, newFull, false, nil)
	if target == "" {
		return nil, err
	}
	relTarget, _ := a.sb.ToRelative(target)
	return []string{relTarget}, err
}

func (a *testFileManagerOrganizerAdapter) SyncCompanions(oldBaseRel, newBaseRel string) error {
	return nil
}

type testFileManagerScannerAdapter struct {
	scanner *scanner.Scanner
	sb      *sandbox.PathSandbox
}

func (a *testFileManagerScannerAdapter) IndexFile(ctx context.Context, relPath string) error {
	full, err := a.sb.Resolve(relPath, false)
	if err != nil {
		return err
	}
	return a.scanner.IndexFile(full, relPath)
}

func (a *testFileManagerScannerAdapter) RemoveFile(ctx context.Context, relPath string) error {
	return a.scanner.RemoveFile(relPath)
}

type testDownloaderJobStarter struct {
	downSvc *downloader.Service
}

func (j *testDownloaderJobStarter) CreateJob(ctx context.Context, rawURL, source string) (string, error) {
	job, err := j.downSvc.CreateJob(ctx, rawURL, source)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

func (j *testDownloaderJobStarter) CreateBackfillJob(ctx context.Context, folder, album, artist, deezerID string, urls []string, numbers []int, positions ...db.BackfillSelection) (string, error) {
	job, err := j.downSvc.CreateBackfillJob(ctx, folder, album, artist, deezerID, urls, numbers, positions...)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
