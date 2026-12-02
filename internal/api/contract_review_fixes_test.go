package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/id3"
	"music-manager/internal/testkit"
)

func TestContract_ReviewFixes_ContractsAndTrailingSlash(t *testing.T) {
	env := setupContractServer(t)

	// 1. P1: POST /files/redownload & /api/files/redownload (choose_source, target_url, optional source_url)
	relTrack := "RedlArtist/RedlAlbum/01. Source Track.mp3"
	absTrack := createTestMP3File(t, env.musicSb, relTrack, "RedlArtist", "RedlAlbum", "Source Track", 1)
	if err := env.scanner.IndexFile(absTrack, relTrack); err != nil {
		t.Fatal(err)
	}

	// choose_source=true creates waiting_source job without source_url in JSON response
	chooseBody, _ := json.Marshal(map[string]any{
		"path":          relTrack,
		"type":          "track",
		"choose_source": true,
	})
	resp := env.doReq(t, http.MethodPost, "/files/redownload", chooseBody, env.adminCookie)
	rawChoose, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /files/redownload (choose_source) = %d (%s)", resp.StatusCode, string(rawChoose))
	}
	var chooseJSON map[string]any
	if err := json.Unmarshal(rawChoose, &chooseJSON); err != nil {
		t.Fatal(err)
	}
	if jobID, ok := chooseJSON["job_id"].(string); !ok || jobID == "" {
		t.Fatalf("expected job_id for waiting-source job, got %s", string(rawChoose))
	}
	if _, hasSourceURL := chooseJSON["source_url"]; hasSourceURL {
		t.Fatalf("expected source_url to be omitted when choose_source=true and track has no source, got %s", string(rawChoose))
	}

	// target_url overrides embedded source and populates source_url
	targetBody, _ := json.Marshal(map[string]any{
		"path":          relTrack,
		"type":          "track",
		"target_url":    "https://soundcloud.com/artist/source-track",
		"choose_source": false,
	})
	resp = env.doReq(t, http.MethodPost, "/api/files/redownload", targetBody, env.adminCookie)
	rawTarget, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(rawTarget), `"source_url":"https://soundcloud.com/artist/source-track"`) {
		t.Fatalf("POST /api/files/redownload (target_url) = %d (%s)", resp.StatusCode, string(rawTarget))
	}

	// disallowed target_url -> 400
	badTargetBody, _ := json.Marshal(map[string]any{
		"path":       relTrack,
		"target_url": "https://evil.example/track/1",
	})
	resp = env.doReq(t, http.MethodPost, "/files/redownload", badTargetBody, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /files/redownload (bad target_url) = %d, want 400", resp.StatusCode)
	}

	// 2. P1: Non-MP3 streaming MIME types (audio/flac) on /api/tracks/{id}/stream & /api/library/stream/{id}/chunks/*
	relFlac := "FlacArtist/FlacAlbum/01. Lossless.flac"
	flacAbs, err := env.musicSb.Resolve(relFlac, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(flacAbs), 0755); err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(flacAbs, []byte("fLaC\x00\x00\x00\x22dummy-flac-frames-0123456789abcdef"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := env.database.Conn().ExecContext(context.Background(), `
		INSERT INTO artists (id, name, clean_name) VALUES (901, 'FlacArtist', 'flacartist');
		INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (901, 'FlacAlbum', 'flacalbum', 901, 'FlacArtist/FlacAlbum');
		INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, bitrate, file_hash, mtime)
		VALUES (901, 901, 901, 'Lossless', 'lossless', ?, 40, 1411, 'flachash901', 1.0);
	`, relFlac); err != nil {
		t.Fatal(err)
	}

	for _, streamPath := range []string{
		"/api/tracks/901/stream",
		"/api/library/stream/901/chunks/seg0.flac",
	} {
		// Full 200
		resp = env.doReq(t, http.MethodGet, streamPath, nil, env.adminCookie)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/flac" {
			t.Fatalf("GET %s = %d ct=%q, want 200 audio/flac", streamPath, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		// Partial 206
		req, _ := http.NewRequest(http.MethodGet, env.server.URL+streamPath, nil)
		req.Header.Set("Range", "bytes=0-3")
		req.AddCookie(env.adminCookie)
		r206, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r206Body, _ := io.ReadAll(r206.Body)
		r206.Body.Close()
		if r206.StatusCode != http.StatusPartialContent || r206.Header.Get("Content-Type") != "audio/flac" || string(r206Body) != "fLaC" {
			t.Fatalf("GET %s Range = %d ct=%q body=%q, want 206 audio/flac fLaC", streamPath, r206.StatusCode, r206.Header.Get("Content-Type"), string(r206Body))
		}
	}

	// 3. P2: WebP cover on GET /tags/cover & /api/tags/cover
	relWebpTrack := "WebpArtist/WebpAlbum/01. Cover Song.mp3"
	createTestMP3File(t, env.musicSb, relWebpTrack, "WebpArtist", "WebpAlbum", "Cover Song", 1)
	webpAbs, err := env.musicSb.Resolve("WebpArtist/WebpAlbum/01. Cover Song.webp", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(webpAbs, []byte("RIFF\x00\x00\x00\x00WEBP"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, coverEndpoint := range []string{"/tags/cover", "/api/tags/cover"} {
		resp = env.doReq(t, http.MethodGet, coverEndpoint+"?path="+url.QueryEscape(relWebpTrack), nil, env.adminCookie)
		cb, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/webp" || string(cb) != "RIFF\x00\x00\x00\x00WEBP" {
			t.Fatalf("GET %s (webp) = %d ct=%q", coverEndpoint, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}

	// 4. P2: BatchSaveTags conditional shapes
	// Shape A: len(tracks)==1 with omitted `album` object (inferred from tracks[0])
	relBatchSingle := "BatchSingle/Raw/01. Solo.mp3"
	createTestMP3File(t, env.musicSb, relBatchSingle, "BatchSingleArtist", "BatchSingleAlbum", "Solo Track", 1)
	shapeA, _ := json.Marshal(map[string]any{
		"source_dir": "BatchSingle/Raw",
		"reorganize": false,
		"tracks": []map[string]any{{
			"path": relBatchSingle, "title": "Solo Track", "artist": "BatchSingleArtist", "year": 2025, "genre": "Indie", "track_number": 1,
		}},
	})
	resp = env.doReq(t, http.MethodPost, "/tags/batch", shapeA, env.adminCookie)
	sbA, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(sbA), `"success":true`) {
		t.Fatalf("POST /tags/batch shape A (no album) = %d (%s)", resp.StatusCode, string(sbA))
	}

	// Shape B: target_album_path provided with omitted `source_dir`
	targetRoot := "TargetArtist/TargetRelease"
	targetRel := targetRoot + "/01. Joined.mp3"
	if _, err := testkit.CreateDummyMP3WithTags(env.musicSb, targetRel, id3.TrackTags{
		Title: "Joined", Artist: "TargetArtist", Album: "TargetRelease", AlbumArtist: "TargetArtist", Year: 2026, TrackNumber: 1,
	}, nil); err != nil {
		t.Fatal(err)
	}
	shapeB, _ := json.Marshal(map[string]any{
		"target_album_path": targetRoot,
		"album":             map[string]any{"album_artist": "TargetArtist", "album": "TargetRelease", "year": 2026, "genre": "Electronic"},
		"tracks": []map[string]any{{
			"path": targetRel, "title": "Joined", "artist": "TargetArtist", "track_number": 1, "disc_number": 1,
		}},
	})
	resp = env.doReq(t, http.MethodPost, "/api/tags/batch", shapeB, env.adminCookie)
	sbB, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(sbB), fmt.Sprintf(`"destination_dir":%q`, targetRoot)) {
		t.Fatalf("POST /api/tags/batch shape B (no source_dir) = %d (%s)", resp.StatusCode, string(sbB))
	}

	// 5. Trailing-slash routes (Chi mounts "/" inside route groups)
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/files/", http.StatusOK},
		{http.MethodGet, "/api/files/", http.StatusOK},
		{http.MethodDelete, "/files/?path=no-such-file.mp3", http.StatusNotFound},
		{http.MethodGet, "/tags/?path=" + url.QueryEscape(relWebpTrack), http.StatusOK},
		{http.MethodGet, "/api/tags/?path=" + url.QueryEscape(relWebpTrack), http.StatusOK},
		{http.MethodGet, "/lyrics/", http.StatusBadRequest},
		{http.MethodGet, "/downloads/", http.StatusOK},
		{http.MethodGet, "/api/downloads/", http.StatusNotFound},
		{http.MethodGet, "/duplicates/", http.StatusOK},
		{http.MethodGet, "/api/duplicates/", http.StatusOK},
		{http.MethodGet, "/tags/audit/", http.StatusOK},
	} {
		r := env.doReq(t, tc.method, tc.path, nil, env.adminCookie)
		rb, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Fatalf("%s %s = %d (%s), want %d", tc.method, tc.path, r.StatusCode, string(rb), tc.want)
		}
	}

	// 6. Authenticated calls to audit mutating/batch ops previously checked only unauth
	resp = env.doReq(t, http.MethodPost, "/api/audit/fix-all-paths", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/audit/fix-all-paths = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodPost, "/api/audit/missing-lyrics/fetch-all", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/audit/missing-lyrics/fetch-all = %d", resp.StatusCode)
	}
}
