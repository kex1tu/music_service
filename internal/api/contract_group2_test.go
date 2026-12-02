package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/features/downloader"
	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
	"music-manager/internal/testkit"
)

func createTestMP3File(t *testing.T, sb *sandbox.PathSandbox, relPath, artist, album, title string, trackNum int) string {
	t.Helper()
	absPath, err := testkit.CreateDummyMP3WithTags(sb, relPath, id3.TrackTags{
		Title:       title,
		Artist:      artist,
		Album:       album,
		AlbumArtist: artist,
		Year:        2026,
		Genre:       "Electronic",
		TrackNumber: trackNum,
		TrackTotal:  1,
		DiscNumber:  1,
		DiscTotal:   1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return absPath
}

func TestContract_Group2_FilesStreamAndConfirmRedownload(t *testing.T) {
	env := setupContractServer(t)

	// Seed a real MP3 file in MUSIC_DIR and index it
	relTrack := "Artist/Album/01. Track One.mp3"
	fullTrack := createTestMP3File(t, env.musicSb, relTrack, "Artist", "Album", "Track One", 1)
	if err := env.scanner.IndexFile(fullTrack, relTrack); err != nil {
		t.Fatal(err)
	}
	tracks, _, err := env.fileManagerSvc.ListLibraryTracks(context.Background(), "", 10, 0)
	if err != nil || len(tracks) == 0 {
		t.Fatalf("expected indexed track, err=%v len=%d", err, len(tracks))
	}
	trackIDStr := fmt.Sprintf("%d", tracks[0].ID)

	// 1. Unauthorized checks -> 401
	for _, tc := range []struct {
		method, path string
	}{
		{"GET", "/api/files"},
		{"DELETE", "/api/files?path=x"},
		{"POST", "/api/files/rename"},
		{"POST", "/files/rename"},
		{"GET", "/api/files/search?q=Track"},
		{"POST", "/files/reorganize"},
		{"POST", "/files/redownload/job-1/confirm"},
		{"POST", "/api/files/redownload/job-1/confirm"},
		{"GET", "/files/stream?path=" + url.QueryEscape(relTrack)},
		{"GET", "/api/stream?path=" + url.QueryEscape(relTrack)},
		{"GET", "/api/library/stream/" + trackIDStr + "/chunks"},
		{"GET", "/api/library/stream/" + trackIDStr + "/chunks/seg01.bin"},
	} {
		resp := env.doReq(t, tc.method, tc.path, nil, nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth expected 401, got %d", tc.method, tc.path, resp.StatusCode)
		}
	}

	// 2. GET /api/files & /api/files/search
	listResp := env.doReq(t, "GET", "/api/files?path=Artist/Album", nil, env.adminCookie)
	var listing struct {
		CurrentPath string `json:"current_path"`
		TotalFiles  int    `json:"total_files"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listing)
	listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK || listing.TotalFiles != 1 {
		t.Fatalf("GET /api/files unexpected: code=%d %+v", listResp.StatusCode, listing)
	}

	searchResp := env.doReq(t, "GET", "/api/files/search?q=Track", nil, env.adminCookie)
	var searchRes struct {
		Tracks []map[string]any `json:"tracks"`
	}
	_ = json.NewDecoder(searchResp.Body).Decode(&searchRes)
	searchResp.Body.Close()
	if searchResp.StatusCode != http.StatusOK || len(searchRes.Tracks) != 1 {
		t.Fatalf("GET /api/files/search unexpected: code=%d %+v", searchResp.StatusCode, searchRes)
	}

	// 3. StreamAudio & StreamTrack (200, 206 Range, 416 bad Range, 403 traversal, 404 missing)
	for _, streamPath := range []string{
		"/files/stream?path=" + url.QueryEscape(relTrack),
		"/api/stream?path=" + url.QueryEscape(relTrack),
		"/api/library/stream/" + trackIDStr + "/chunks",
		"/api/library/stream/" + trackIDStr + "/chunks/seg001.ts",
	} {
		// Full 200
		fullResp := env.doReq(t, "GET", streamPath, nil, env.adminCookie)
		fullBytes, _ := io.ReadAll(fullResp.Body)
		fullResp.Body.Close()
		if fullResp.StatusCode != http.StatusOK || len(fullBytes) == 0 || fullResp.Header.Get("Accept-Ranges") != "bytes" {
			t.Fatalf("GET %s expected 200 Accept-Ranges=bytes, got %d len=%d", streamPath, fullResp.StatusCode, len(fullBytes))
		}

		// Partial 206 Range
		reqRange, _ := http.NewRequest("GET", env.server.URL+streamPath, nil)
		reqRange.AddCookie(env.adminCookie)
		reqRange.Header.Set("Range", "bytes=0-15")
		rResp, err := env.server.Client().Do(reqRange)
		if err != nil {
			t.Fatal(err)
		}
		rBytes, _ := io.ReadAll(rResp.Body)
		rResp.Body.Close()
		if rResp.StatusCode != http.StatusPartialContent || len(rBytes) != 16 || rResp.Header.Get("Content-Range") == "" {
			t.Fatalf("GET %s Range expected 206 len=16, got %d len=%d Content-Range=%q", streamPath, rResp.StatusCode, len(rBytes), rResp.Header.Get("Content-Range"))
		}

		// Out-of-bounds Range -> 416
		reqBadRange, _ := http.NewRequest("GET", env.server.URL+streamPath, nil)
		reqBadRange.AddCookie(env.adminCookie)
		reqBadRange.Header.Set("Range", "bytes=99999999-")
		brResp, err := env.server.Client().Do(reqBadRange)
		if err != nil {
			t.Fatal(err)
		}
		brResp.Body.Close()
		if brResp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
			t.Fatalf("GET %s bad Range expected 416, got %d", streamPath, brResp.StatusCode)
		}
	}

	// Traversal on /api/stream -> blocked by sandbox; in commit 2220e82 ResolvePath returns ErrSandboxViolation without wrapping sandbox.ErrPathTraversal, so StreamAudio returns 404
	travResp := env.doReq(t, "GET", "/api/stream?path=../../etc/passwd", nil, env.adminCookie)
	travResp.Body.Close()
	if travResp.StatusCode != http.StatusNotFound {
		t.Fatalf("traversal on /api/stream in 2220e82 expected 404, got %d", travResp.StatusCode)
	}

	// 4. RenameFile (/files/rename & /api/files/rename) + Reorganize
	renBad := env.doReq(t, "POST", "/api/files/rename", []byte(`{"oldPath":"../../etc/passwd","newPath":"x.mp3"}`), env.adminCookie)
	renBad.Body.Close()
	if renBad.StatusCode != http.StatusForbidden {
		t.Fatalf("rename traversal expected 403, got %d", renBad.StatusCode)
	}

	renPayload, _ := json.Marshal(map[string]string{
		"oldPath": relTrack,
		"newPath": "Artist/Album/01. Track Renamed.mp3",
	})
	renOK := env.doReq(t, "POST", "/api/files/rename", renPayload, env.adminCookie)
	renOK.Body.Close()
	if renOK.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/files/rename expected 200, got %d", renOK.StatusCode)
	}

	renBack, _ := json.Marshal(map[string]string{
		"oldPath": "Artist/Album/01. Track Renamed.mp3",
		"newPath": relTrack,
	})
	renOK2 := env.doReq(t, "POST", "/files/rename", renBack, env.adminCookie)
	renOK2.Body.Close()
	if renOK2.StatusCode != http.StatusOK {
		t.Fatalf("POST /files/rename expected 200, got %d", renOK2.StatusCode)
	}

	reorgResp := env.doReq(t, "POST", "/files/reorganize?dry_run=true", nil, env.adminCookie)
	reorgResp.Body.Close()
	if reorgResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /files/reorganize expected 200, got %d", reorgResp.StatusCode)
	}

	// 5. ConfirmRedownload boundaries (400, 409, and 200)
	badConf := env.doReq(t, "POST", "/api/files/redownload/job-1/confirm", []byte(`{"track_ids":[]}`), env.adminCookie)
	badConf.Body.Close()
	if badConf.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty track_ids expected 400, got %d", badConf.StatusCode)
	}
	missingConf := env.doReq(t, "POST", "/files/redownload/no-such-job/confirm", []byte(`{"track_ids":["t1"]}`), env.adminCookie)
	missingConf.Body.Close()
	if missingConf.StatusCode != http.StatusConflict {
		t.Fatalf("missing job confirm expected 409, got %d", missingConf.StatusCode)
	}

	// Stage a real redownload job via /api/files/redownload and confirm it
	redlReq, _ := json.Marshal(map[string]any{
		"path":       relTrack,
		"type":       "track",
		"target_url": "https://soundcloud.com/artist/track-one",
	})
	redlResp := env.doReq(t, "POST", "/api/files/redownload", redlReq, env.adminCookie)
	var redlBody struct {
		JobID string `json:"job_id"`
	}
	_ = json.NewDecoder(redlResp.Body).Decode(&redlBody)
	redlResp.Body.Close()
	if redlResp.StatusCode != http.StatusOK || redlBody.JobID == "" {
		t.Fatalf("POST /api/files/redownload expected 200, got %d %+v", redlResp.StatusCode, redlBody)
	}
	job, ok := env.downloaderSvc.GetJob(redlBody.JobID)
	if !ok {
		t.Fatal("redownload job missing")
	}
	stagedRel := filepath.Join(job.ID, "converted", "01. Track One.mp3")
	createTestMP3File(t, env.tmpSb, stagedRel, "Artist", "Album", "Track One", 1)
	job.UpdateTrack(0, func(tr *resolver.ResolvedTrack) {
		tr.Status = "ready"
		tr.ConvertedPath = &stagedRel
	})
	job.SetStatus(downloader.StatusReady)
	if _, err := env.database.Conn().Exec(`UPDATE download_jobs SET status = 'READY' WHERE id = ?`, job.ID); err != nil {
		t.Fatal(err)
	}

	confPayload, _ := json.Marshal(map[string]any{"track_ids": []string{job.Tracks[0].TrackID}})
	confResp := env.doReq(t, "POST", "/api/files/redownload/"+job.ID+"/confirm", confPayload, env.adminCookie)
	var confBody struct {
		Results []struct {
			TrackID string `json:"track_id"`
			Path    string `json:"path"`
			Error   string `json:"error"`
		} `json:"results"`
	}
	_ = json.NewDecoder(confResp.Body).Decode(&confBody)
	confResp.Body.Close()
	if confResp.StatusCode != http.StatusOK || len(confBody.Results) != 1 || confBody.Results[0].Error != "" {
		t.Fatalf("confirm redownload unexpected: code=%d %+v", confResp.StatusCode, confBody)
	}

	// 6. DELETE /api/files
	delResp := env.doReq(t, "DELETE", "/api/files?path="+urlQueryEscape(confBody.Results[0].Path), nil, env.adminCookie)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/files expected 200, got %d", delResp.StatusCode)
	}
}

func urlQueryEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, " ", "%20"), "&", "%26")
}

func TestContract_Group2_TagsPuddletagAndDeezer(t *testing.T) {
	dzMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/album"):
			_, _ = w.Write([]byte(`{"data":[{"id":101,"title":"Test Album","nb_tracks":1,"cover_xl":"https://img.example.com/a.jpg","artist":{"id":1,"name":"Test Artist"}}]}`))
		case strings.HasPrefix(r.URL.Path, "/search/track"):
			_, _ = w.Write([]byte(`{"data":[{"id":202,"title":"Test Track","duration":180,"artist":{"id":1,"name":"Test Artist"},"album":{"id":101,"title":"Test Album","cover_xl":"https://img.example.com/a.jpg"}}]}`))
		case r.URL.Path == "/album/101":
			_, _ = w.Write([]byte(`{"id":101,"title":"Test Album","release_date":"2026-01-01","cover_xl":"https://img.example.com/a.jpg","artist":{"id":1,"name":"Test Artist"},"genres":{"data":[{"name":"Electronic"}]},"tracks":{"data":[{"id":202,"title":"Test Track","duration":180,"track_position":1,"disk_number":1,"artist":{"name":"Test Artist"}}]}}`))
		case r.URL.Path == "/track/202":
			_, _ = w.Write([]byte(`{"id":202,"title":"Test Track","duration":180,"track_position":1,"disk_number":1,"isrc":"US12345","artist":{"id":1,"name":"Test Artist"},"album":{"id":101,"title":"Test Album","release_date":"2026-01-01","cover_xl":"https://img.example.com/a.jpg","artist":{"name":"Test Artist"},"genres":{"data":[{"name":"Electronic"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(dzMock.Close)

	env := setupContractServer(t)
	env.deezerClient.SetBaseURL(dzMock.URL)

	relTrack := "TagArtist/TagAlbum/01. Track.mp3"
	createTestMP3File(t, env.musicSb, relTrack, "TagArtist", "TagAlbum", "Track", 1)

	// 1. Unauthorized checks across Group 2 tags/puddletag routes -> 401
	for _, tc := range []struct {
		method, path string
	}{
		{"GET", "/api/tags?path=" + url.QueryEscape(relTrack)},
		{"POST", "/api/tags"},
		{"POST", "/api/tags/batch"},
		{"PUT", "/api/tags/batch"},
		{"POST", "/puddletag/batch"},
		{"POST", "/api/puddletag/batch"},
		{"POST", "/files/rename-pattern"},
		{"POST", "/api/tags/rename-pattern"},
		{"POST", "/puddletag/rename-pattern"},
		{"POST", "/api/puddletag/rename-pattern"},
		{"GET", "/api/tags/cover?path=" + url.QueryEscape(relTrack)},
		{"GET", "/api/tags/covers/search?query=test"},
		{"POST", "/api/tags/recognize-audio"},
		{"GET", "/tags/search-deezer-albums?query=test"},
		{"GET", "/tags/deezer/albums?query=test"},
		{"GET", "/api/tags/deezer/albums?query=test"},
		{"GET", "/tags/deezer-album-details?id=101"},
		{"GET", "/tags/deezer/albums/101"},
		{"GET", "/api/tags/deezer/albums/101"},
		{"GET", "/tags/search-deezer-tracks?query=test"},
		{"GET", "/tags/deezer/tracks?query=test"},
		{"GET", "/api/tags/deezer/tracks?query=test"},
		{"GET", "/tags/deezer-track-details?id=202"},
		{"GET", "/tags/deezer/tracks/202"},
		{"GET", "/api/tags/deezer/tracks/202"},
	} {
		resp := env.doReq(t, tc.method, tc.path, nil, nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth expected 401, got %d", tc.method, tc.path, resp.StatusCode)
		}
	}

	// 2. GET/POST /api/tags
	getResp := env.doReq(t, "GET", "/api/tags?path="+urlQueryEscape(relTrack), nil, env.adminCookie)
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tags expected 200, got %d", getResp.StatusCode)
	}

	savePayload, _ := json.Marshal(id3.TrackTags{
		Path:        relTrack,
		Title:       "Updated Title",
		Artist:      "TagArtist",
		Album:       "TagAlbum",
		AlbumArtist: "TagArtist",
		TrackNumber: 1,
		DiscNumber:  1,
	})
	postResp := env.doReq(t, "POST", "/api/tags", savePayload, env.adminCookie)
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/tags expected 200, got %d", postResp.StatusCode)
	}

	for _, endpoint := range []string{"/tags", "/api/tags"} {
		resp := env.doReq(t, http.MethodPost, endpoint, []byte(`{"path":"TagArtist/TagAlbum/01. Track.lrc"}`), env.adminCookie)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s with a non-MP3 path returned %d, want 400", endpoint, resp.StatusCode)
		}
	}

	// 3. BatchSaveTags parity: POST/PUT /api/tags/batch, POST /puddletag/batch, POST /api/puddletag/batch
	batchPayload, _ := json.Marshal(map[string]any{
		"source_dir": "TagArtist/TagAlbum",
		"reorganize": false,
		"album": map[string]any{
			"album_artist": "TagArtist",
			"album":        "TagAlbum",
			"genre":        "Electronic",
		},
		"tracks": []id3.TrackTags{
			{Path: relTrack, Title: "Batch Title", Artist: "TagArtist", Album: "TagAlbum", AlbumArtist: "TagArtist", TrackNumber: 1, DiscNumber: 1},
		},
	})
	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/tags/batch"},
		{"PUT", "/api/tags/batch"},
		{"POST", "/puddletag/batch"},
		{"POST", "/api/puddletag/batch"},
	} {
		r := env.doReq(t, tc.method, tc.path, batchPayload, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s %s expected 200, got %d", tc.method, tc.path, r.StatusCode)
		}
	}

	// 4. RenamePattern 4-way alias parity (dry_run) on a fresh file
	rpTrack := "RenameArtist/RenameAlbum/01. OldName.mp3"
	createTestMP3File(t, env.musicSb, rpTrack, "RenameArtist", "RenameAlbum", "OldName", 1)
	rpPayload, _ := json.Marshal(map[string]any{
		"dry_run": true,
		"items":   []map[string]string{{"current_path": rpTrack, "new_name": "01. NewName.mp3"}},
	})
	for _, p := range []string{"/files/rename-pattern", "/api/tags/rename-pattern", "/puddletag/rename-pattern", "/api/puddletag/rename-pattern"} {
		r := env.doReq(t, "POST", p, rpPayload, env.adminCookie)
		var items []map[string]any
		_ = json.NewDecoder(r.Body).Decode(&items)
		r.Body.Close()
		if r.StatusCode != http.StatusOK || len(items) != 1 || items[0]["status"] != "ok" {
			t.Fatalf("POST %s expected 200 status=ok, got %d %+v", p, r.StatusCode, items)
		}
	}

	// 5. Cover not found -> 404, Covers search empty -> 200 [], RecognizeAudio -> 200 {recognized:false}
	cov404 := env.doReq(t, "GET", "/api/tags/cover?path="+urlQueryEscape(relTrack), nil, env.adminCookie)
	cov404.Body.Close()
	if cov404.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /api/tags/cover without cover expected 404, got %d", cov404.StatusCode)
	}
	covSearch := env.doReq(t, "GET", "/api/tags/covers/search", nil, env.adminCookie)
	covBytes, _ := io.ReadAll(covSearch.Body)
	covSearch.Body.Close()
	if covSearch.StatusCode != http.StatusOK || strings.TrimSpace(string(covBytes)) != "[]" {
		t.Fatalf("GET /api/tags/covers/search empty expected 200 [], got %d %s", covSearch.StatusCode, string(covBytes))
	}
	recResp := env.doReq(t, "POST", "/api/tags/recognize-audio", []byte(`{"path":"missing.mp3"}`), env.adminCookie)
	var recBody map[string]any
	_ = json.NewDecoder(recResp.Body).Decode(&recBody)
	recResp.Body.Close()
	if recResp.StatusCode != http.StatusOK || recBody["recognized"] != false {
		t.Fatalf("POST /api/tags/recognize-audio expected 200 recognized=false, got %d %+v", recResp.StatusCode, recBody)
	}

	// 6. Deezer album/track search & details aliases
	for _, p := range []string{"/tags/search-deezer-albums?query=test", "/tags/deezer/albums?query=test", "/api/tags/deezer/albums?query=test"} {
		r := env.doReq(t, "GET", p, nil, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.StatusCode)
		}
	}
	for _, p := range []string{"/tags/deezer-album-details?id=101", "/tags/deezer/albums/101", "/api/tags/deezer/albums/101"} {
		r := env.doReq(t, "GET", p, nil, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.StatusCode)
		}
	}
	for _, p := range []string{"/tags/search-deezer-tracks?query=test", "/tags/deezer/tracks?query=test", "/api/tags/deezer/tracks?query=test"} {
		r := env.doReq(t, "GET", p, nil, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.StatusCode)
		}
	}
	for _, p := range []string{"/tags/deezer-track-details?id=202", "/tags/deezer/tracks/202", "/api/tags/deezer/tracks/202"} {
		r := env.doReq(t, "GET", p, nil, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.StatusCode)
		}
	}
}
