package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/api/handlers"
	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/db"
	featureAudit "music-manager/internal/features/audit"
	featureDownloader "music-manager/internal/features/downloader"
	featureFileManager "music-manager/internal/features/filemanager"
	featureRadar "music-manager/internal/features/radar"
	featureTagEditor "music-manager/internal/features/tageditor"
	"music-manager/internal/services/censorcheck"
	"music-manager/internal/services/lyrics"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/radar"
	"music-manager/internal/services/resolver"
	"music-manager/internal/services/scanner"
)

type contractEnv struct {
	server            *httptest.Server
	router            http.Handler
	cfg               *config.Config
	database          *db.DB
	musicSb           *sandbox.PathSandbox
	tmpSb             *sandbox.PathSandbox
	scanner           *scanner.Scanner
	downloaderSvc     *featureDownloader.Service
	downloaderMod     *featureDownloader.Module
	tagEditorSvc      *featureTagEditor.Service
	fileManagerSvc    *featureFileManager.Service
	auditSvc          *featureAudit.Service
	radarSvc          *featureRadar.Service
	deezerClient      *resolver.DeezerClient
	mbClient          *resolver.MusicBrainzClient
	ytMusicClient     *resolver.YouTubeMusicClient
	itunesClient      *resolver.ITunesClient
	scSearcher        *resolver.SoundCloudSetSearcher
	adminCookie       *http.Cookie
}

func setupContractServer(t *testing.T, opts ...func(*config.Config)) *contractEnv {
	t.Helper()
	t.Setenv("MUSIC_MANAGER_TEST_MODE", "1")

	tempDir := t.TempDir()
	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	if err := os.MkdirAll(musicDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		t.Fatal(err)
	}

	musicSb, err := sandbox.NewPathSandbox(musicDir)
	if err != nil {
		t.Fatal(err)
	}
	tmpSb, err := sandbox.NewPathSandbox(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	pwHash, err := auth.HashPassword("contract_pass")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Host:                    "127.0.0.1",
		Port:                    8010,
		MusicDir:                musicDir,
		TmpDir:                  tmpDir,
		DatabasePath:            filepath.Join(tempDir, "contract.db"),
		SecretKey:               "contract_secret_key_long_enough_123456",
		AdminLogin:              "admin",
		AdminPasswordHash:       pwHash,
		SessionCookieName:       "music_manager_session",
		SessionTTL:              3600,
		MaxConcurrentDownloads:  2,
		RadarScanIntervalHours:  24,
	}
	for _, fn := range opts {
		fn(cfg)
	}

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	deezerClient := resolver.NewDeezerClient()
	itunesClient := resolver.NewITunesClient(nil)
	ytMusicClient := resolver.NewYouTubeMusicClient("")
	scSearcher := resolver.NewSoundCloudSetSearcher("")
	audioMatcher := resolver.NewAudioMatcher("")
	audioMatcher.SetConfig(cfg)
	audioMatcher.SetCatalogClients(deezerClient, itunesClient)
	sourceResolver := resolver.NewSourceResolver(deezerClient, audioMatcher, "", "", "")
	sourceResolver.SetFullReleaseMatcher(resolver.NewFullReleaseMatcher(ytMusicClient, scSearcher))

	scannerSvc := scanner.NewScanner(musicSb, database, deezerClient, tmpSb)
	organizerSvc := organizer.NewService(musicSb, tmpSb)
	organizerSvc.SetTrackChanger(scannerSvc)
	lyricsSvc := lyrics.NewService(musicSb)

	downloaderRepo := featureDownloader.NewRepository(database.Conn())
	downloaderSvc := featureDownloader.NewService(featureDownloader.ServiceConfig{
		Repo:          downloaderRepo,
		Resolver:      sourceResolver,
		Matcher:       audioMatcher,
		Lyrics:        lyricsSvc,
		TmpSandbox:    tmpSb,
		MusicSandbox:  musicSb,
		MaxConcurrent: cfg.MaxConcurrentDownloads,
	})
	downloaderSvc.PauseQueue()
	if err := downloaderSvc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = downloaderSvc.Close() })
	downloaderMod := featureDownloader.NewModule(downloaderSvc, deezerClient)

	mbClient := resolver.NewMusicBrainzClient(cfg.MusicBrainzUserToken)
	mbClient.SetOAuthConfig(cfg.MusicBrainzClientID, cfg.MusicBrainzClientSecret, cfg.MusicBrainzRedirectURI)
	shazamProvider := resolver.NewShazamProvider(itunesClient)

	tagRepo := featureTagEditor.NewRepository(database.Conn())
	tagEditorSvc := featureTagEditor.NewService(featureTagEditor.ServiceConfig{
		MusicSandbox:    musicSb,
		TmpSandbox:      tmpSb,
		Repo:            tagRepo,
		TrackIndex:      scannerSvc,
		Organizer:       organizerSvc,
		Deezer:          deezerClient,
		MusicBrainz:     mbClient,
		Shazam:          shazamProvider,
		Lyrics:          lyricsSvc,
		Enricher:        sourceResolver.Enricher(),
		TokenStore:      tagRepo,
		MusicBrainzConf: featureTagEditor.MusicBrainzConfig{ClientID: cfg.MusicBrainzClientID, ClientSecret: cfg.MusicBrainzClientSecret, RedirectURI: cfg.MusicBrainzRedirectURI},
		RedirectURI:     cfg.MusicBrainzRedirectURI,
	})
	tagEditorMod := featureTagEditor.NewModule(tagEditorSvc)

	censorshipAudit, err := featureAudit.NewCensorshipAudit(database.Conn(), musicSb, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	auditRepo := featureAudit.NewRepository(database.Conn())
	dlAdapter := &contractDownloaderAdapter{svc: downloaderSvc}
	auditSvc := featureAudit.NewService(featureAudit.ServiceConfig{
		Censorship:      censorshipAudit,
		MusicSandbox:    musicSb,
		TmpSandbox:      tmpSb,
		Repo:            auditRepo,
		DB:              database.Conn(),
		JobStarter:      dlAdapter,
		BackfillStarter: dlAdapter,
		Organizer:       organizerSvc,
		Scanner:         scannerSvc,
		TrackIndex:      scannerSvc,
		DeletionIndex:   scannerSvc,
		Lyrics:          lyricsSvc,
		Enricher:        sourceResolver.Enricher(),
		Deezer:          deezerClient,
		YTMusic:         ytMusicClient,
		ITunes:          itunesClient,
	})
	t.Cleanup(func() { _ = auditSvc.Close() })
	auditMod := featureAudit.NewModule(auditSvc)

	fileManagerRepo := featureFileManager.NewRepository(database.Conn())
	fileManagerSvc := featureFileManager.NewService(featureFileManager.ServiceConfig{
		MusicSandbox:        musicSb,
		TmpSandbox:          tmpSb,
		Repo:                fileManagerRepo,
		Organizer:           &contractFMOrganizer{sb: musicSb, index: scannerSvc},
		LibraryIndex:        scannerSvc,
		Scanner:             &contractFMScanner{scanner: scannerSvc, sb: musicSb},
		JobCreator:          dlAdapter,
		SourceFinder:        &contractFMSourceFinder{deezer: deezerClient, matcher: audioMatcher},
		RedownloadQueue:     downloaderSvc,
		RedownloadOrganizer: organizerSvc,
	})
	fileManagerMod := featureFileManager.NewModule(fileManagerSvc)

	discogAgg := resolver.NewDiscographyAggregator(deezerClient, mbClient, itunesClient, database)
	radarEngine := radar.NewService(database, discogAgg, cfg)
	radarRepo := featureRadar.NewRepository(database.Conn())
	radarSvc := featureRadar.NewService(featureRadar.ServiceConfig{
		Repo:    radarRepo,
		Scanner: radarEngine,
	})
	radarMod := featureRadar.NewModule(radarSvc)

	authHandler := handlers.NewAuthHandler(cfg)
	tagHandler := handlers.NewTagHandler(musicSb, tmpSb, organizerSvc, deezerClient, sourceResolver.Enricher())
	tagHandler.SetDB(database)
	tagHandler.SetConfig(cfg)
	tagHandler.SetMusicBrainz(mbClient)
	tagHandler.SetShazam(shazamProvider)
	lyricsHandler := handlers.NewLyricsHandler(lyricsSvc)
	radarHandler := handlers.NewRadarHandler(radarEngine, database)

	router := NewRouter(RouterParams{
		Config:            cfg,
		AuthHandler:       authHandler,
		DownloaderModule:  downloaderMod,
		AuditModule:       auditMod,
		TagEditorModule:   tagEditorMod,
		FileManagerModule: fileManagerMod,
		RadarModule:       radarMod,
		TagHandler:        tagHandler,
		LyricsHandler:     lyricsHandler,
		RadarHandler:      radarHandler,
	})

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	env := &contractEnv{
		server:         server,
		router:         router,
		cfg:            cfg,
		database:       database,
		musicSb:        musicSb,
		tmpSb:          tmpSb,
		scanner:        scannerSvc,
		downloaderSvc:  downloaderSvc,
		downloaderMod:  downloaderMod,
		tagEditorSvc:   tagEditorSvc,
		fileManagerSvc: fileManagerSvc,
		auditSvc:       auditSvc,
		radarSvc:       radarSvc,
		deezerClient:   deezerClient,
		mbClient:       mbClient,
		ytMusicClient:  ytMusicClient,
		itunesClient:   itunesClient,
		scSearcher:     scSearcher,
	}
	env.adminCookie = env.loginAdmin(t)
	return env
}

func (e *contractEnv) loginAdmin(t *testing.T) *http.Cookie {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{"login": "admin", "password": "contract_pass"})
	resp, err := http.Post(e.server.URL+"/api/auth/login", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 login, got %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == e.cfg.SessionCookieName {
			return c
		}
	}
	t.Fatalf("session cookie %q missing", e.cfg.SessionCookieName)
	return nil
}

func (e *contractEnv) doReq(t *testing.T, method, path string, body []byte, cookie *http.Cookie, contentType ...string) *http.Response {
	t.Helper()
	var rBody *bytes.Reader
	if body != nil {
		rBody = bytes.NewReader(body)
	} else {
		rBody = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, e.server.URL+path, rBody)
	if err != nil {
		t.Fatal(err)
	}
	if len(contentType) > 0 && contentType[0] != "" {
		req.Header.Set("Content-Type", contentType[0])
	} else if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

type contractDownloaderAdapter struct {
	svc *featureDownloader.Service
}

func (a *contractDownloaderAdapter) CreateJob(ctx context.Context, rawURL, source string) (string, error) {
	job, err := a.svc.CreateJob(ctx, rawURL, source)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

func (a *contractDownloaderAdapter) CreateBackfillJob(ctx context.Context, targetAlbumPath, albumTitle, artistName, deezerAlbumID string, trackURLs []string, trackNumbers []int, positions ...db.BackfillSelection) (string, error) {
	job, err := a.svc.CreateBackfillJob(ctx, targetAlbumPath, albumTitle, artistName, deezerAlbumID, trackURLs, trackNumbers, positions...)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

type contractFMOrganizer struct {
	sb    *sandbox.PathSandbox
	index organizer.TrackChanger
}

func (a *contractFMOrganizer) RenameFile(oldRel, newRel string) ([]string, error) {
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

func (a *contractFMOrganizer) SyncCompanions(oldBaseRel, newBaseRel string) error {
	return nil
}

type contractFMScanner struct {
	scanner *scanner.Scanner
	sb      *sandbox.PathSandbox
}

func (a *contractFMScanner) IndexFile(ctx context.Context, relPath string) error {
	full, err := a.sb.Resolve(relPath, false)
	if err != nil {
		return err
	}
	return a.scanner.IndexFile(full, relPath)
}

func (a *contractFMScanner) RemoveFile(ctx context.Context, relPath string) error {
	return a.scanner.RemoveFile(relPath)
}

type contractFMSourceFinder struct {
	deezer  *resolver.DeezerClient
	matcher *resolver.AudioMatcher
}

func (f *contractFMSourceFinder) FindTrackURL(ctx context.Context, artist, title, album string, duration int) (string, error) {
	if f.deezer != nil && (artist != "" || title != "") {
		tracks, err := f.deezer.SearchTracks(ctx, fmt.Sprintf("%s %s", artist, title))
		if err == nil && len(tracks) > 0 {
			return fmt.Sprintf("https://www.deezer.com/track/%d", tracks[0].ID), nil
		}
	}
	return "", fmt.Errorf("source not found for track %s - %s", artist, title)
}

func (f *contractFMSourceFinder) FindAlbumURL(ctx context.Context, artist, album string) (string, error) {
	if f.deezer != nil && (artist != "" || album != "") {
		albums, err := f.deezer.SearchAlbums(ctx, fmt.Sprintf("%s %s", artist, album))
		if err == nil && len(albums) > 0 {
			return fmt.Sprintf("https://www.deezer.com/album/%d", albums[0].ID), nil
		}
	}
	return "", fmt.Errorf("source not found for album %s - %s", artist, album)
}

var _ censorcheck.Transcriber = nil
