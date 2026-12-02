package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/id3"
	"music-manager/internal/testkit"
)

func TestContract_Group5_SystemAuthAndDownloads(t *testing.T) {
	env := setupContractServer(t)

	// Mock Deezer/iTunes for preflight & discography without real network.
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/artist/42/albums"):
			_, _ = io.WriteString(w, `{"data":[{"id":302127,"title":"Discovery","cover_xl":"https://cdn.example/disc.jpg","release_date":"2001-03-12","record_type":"album","nb_tracks":1}]}`)
		case strings.HasPrefix(p, "/artist/42"):
			_, _ = io.WriteString(w, `{"id":42,"name":"Daft Punk","picture_xl":"https://cdn.example/dp.jpg"}`)
		case strings.HasPrefix(p, "/album/302127"):
			_, _ = io.WriteString(w, `{
				"id":302127,"title":"Discovery","cover_xl":"https://cdn.example/disc.jpg","release_date":"2001-03-12",
				"nb_tracks":1,"artist":{"id":42,"name":"Daft Punk"},
				"genres":{"data":[{"name":"Electronic"}]},
				"tracks":{"data":[{"id":3135556,"title":"One More Time","track_position":1,"disk_number":1,"duration":320,"artist":{"id":42,"name":"Daft Punk"}}]}
			}`)
		case strings.HasPrefix(p, "/track/3135556"):
			_, _ = io.WriteString(w, `{
				"id":3135556,"title":"One More Time","track_position":1,"disk_number":1,"duration":320,"release_date":"2001-03-12",
				"artist":{"id":42,"name":"Daft Punk"},
				"album":{"id":302127,"title":"Discovery","cover_xl":"https://cdn.example/disc.jpg"}
			}`)
		default:
			_, _ = io.WriteString(w, `{"data":[]}`)
		}
	}))
	defer mockUpstream.Close()
	env.deezerClient.SetBaseURL(mockUpstream.URL)
	env.itunesClient.SetBaseURL(mockUpstream.URL)

	// 1. Health GET and HEAD (public)
	for _, m := range []string{http.MethodGet, http.MethodHead} {
		resp := env.doReq(t, m, "/api/health", nil, nil)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s /api/health = %d, want 200", m, resp.StatusCode)
		}
		if m == http.MethodGet && !strings.Contains(string(body), `"music-manager"`) {
			t.Fatalf("GET /api/health unexpected body: %s", string(body))
		}
		if m == http.MethodHead && len(body) != 0 {
			t.Fatalf("HEAD /api/health should have empty body, got %q", string(body))
		}
	}

	// 2. Auth flow: /api/auth/me unauthenticated -> login errors -> login ok -> me true -> logout -> me false
	resp := env.doReq(t, http.MethodGet, "/api/auth/me", nil, nil)
	var me map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || me["authenticated"] != false {
		t.Fatalf("unauth /api/auth/me = %d %+v", resp.StatusCode, me)
	}

	for _, tc := range []struct {
		body string
		want int
	}{
		{"{bad", http.StatusBadRequest},
		{`{"login":"admin","password":"wrong"}`, http.StatusUnauthorized},
	} {
		r := env.doReq(t, http.MethodPost, "/api/auth/login", []byte(tc.body), nil)
		ct := r.Header.Get("Content-Type")
		r.Body.Close()
		if r.StatusCode != tc.want || !strings.HasPrefix(ct, "text/plain") {
			t.Fatalf("login %s = %d (ct=%q), want %d text/plain", tc.body, r.StatusCode, ct, tc.want)
		}
	}

	resp = env.doReq(t, http.MethodPost, "/api/auth/login", []byte(`{"login":"admin","password":"contract_pass"}`), nil)
	var loginRes struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	cookies := resp.Cookies()
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !loginRes.Success || len(cookies) == 0 {
		t.Fatalf("login ok = %d %+v cookies=%d", resp.StatusCode, loginRes, len(cookies))
	}
	if !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie missing HttpOnly/SameSiteStrict: %+v", cookies[0])
	}

	resp = env.doReq(t, http.MethodGet, "/api/auth/me", nil, cookies[0])
	_ = json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || me["authenticated"] != true || me["login"] != "admin" {
		t.Fatalf("auth /api/auth/me = %d %+v", resp.StatusCode, me)
	}

	resp = env.doReq(t, http.MethodPost, "/api/auth/logout", nil, cookies[0])
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"success":true`) {
		t.Fatalf("logout = %d (%s)", resp.StatusCode, string(b))
	}

	// 3. Downloads transferred contracts
	// Preflight
	resp = env.doReq(t, http.MethodPost, "/downloads/preflight", []byte(`{"url":"https://www.deezer.com/album/302127","source":"deezer"}`), env.adminCookie)
	var preflight map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&preflight)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || preflight["preflight_id"] == "" {
		t.Fatalf("preflight = %d %+v", resp.StatusCode, preflight)
	}

	// Preview audio (400 disallowed domain, 200 audio/mpeg in test mode)
	resp = env.doReq(t, http.MethodGet, "/downloads/preview?url=https://evil.example/x.mp3", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("preview disallowed domain = %d, want 400", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/downloads/preview?url=https://www.deezer.com/track/3135556", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("preview ok = %d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// Discography
	resp = env.doReq(t, http.MethodGet, "/downloads/discography?url="+url.QueryEscape("https://www.deezer.com/artist/42"), nil, env.adminCookie)
	var discog struct {
		ArtistName    string `json:"artist_name"`
		TotalReleases int    `json:"total_releases"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&discog)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || discog.ArtistName != "Daft Punk" || discog.TotalReleases != 1 {
		t.Fatalf("discography = %d %+v", resp.StatusCode, discog)
	}

	// Pause / Resume
	resp = env.doReq(t, http.MethodPost, "/downloads/pause", nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"is_paused":true`) {
		t.Fatalf("pause = %d (%s)", resp.StatusCode, string(b))
	}

	// Create single & batch jobs
	resp = env.doReq(t, http.MethodPost, "/downloads", []byte(`{"url":"https://www.deezer.com/track/3135556","source":"deezer"}`), env.adminCookie)
	var jobResp map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&jobResp)
	resp.Body.Close()
	jobID, _ := jobResp["id"].(string)
	if resp.StatusCode != http.StatusOK || jobID == "" {
		t.Fatalf("POST /downloads = %d %+v", resp.StatusCode, jobResp)
	}
	if _, ok := jobResp["created_at"].(string); !ok {
		t.Fatalf("DownloadJob.created_at must be string, got %T", jobResp["created_at"])
	}

	resp = env.doReq(t, http.MethodPost, "/downloads/batch", []byte(`{"urls":["https://www.deezer.com/track/3135556"],"source":"deezer"}`), env.adminCookie)
	var batchResp struct {
		JobIDs      []string `json:"job_ids"`
		TotalQueued int      `json:"total_queued"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&batchResp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || batchResp.TotalQueued != 1 || len(batchResp.JobIDs) != 1 {
		t.Fatalf("POST /downloads/batch = %d %+v", resp.StatusCode, batchResp)
	}

	// List, Get, GetTracks, Summary
	resp = env.doReq(t, http.MethodGet, "/downloads", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /downloads = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/downloads/"+jobID, nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /downloads/{id} = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/downloads/"+jobID+"/tracks", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /downloads/{id}/tracks = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/downloads/queue/summary", nil, env.adminCookie)
	var sumMap map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&sumMap)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /downloads/queue/summary = %d", resp.StatusCode)
	}
	for _, key := range []string{"active_jobs", "queued_jobs", "completed_jobs", "error_jobs", "total_tracks", "completed_tracks", "overall_progress", "is_paused"} {
		if _, exists := sumMap[key]; !exists {
			t.Fatalf("QueueSummary missing expected Go field %q: %+v", key, sumMap)
		}
	}

	// Retry nonexistent -> 400; Delete missing -> 200 idempotent; Delete imported=true -> 200 deleted/pending; Clear/Delete completed -> 200
	resp = env.doReq(t, http.MethodPost, "/downloads/missing-job/retry", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /downloads/missing/retry = %d, want 400", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodDelete, "/downloads/missing-job", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /downloads/missing = %d, want 200", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodDelete, "/downloads/"+jobID+"?imported=true", nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"pending"`) {
		t.Fatalf("DELETE /downloads/{id}?imported=true = %d (%s)", resp.StatusCode, string(b))
	}
	resp = env.doReq(t, http.MethodDelete, "/downloads/"+jobID, nil, env.adminCookie)
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"deleted"`) {
		t.Fatalf("DELETE /downloads/{id} = %d (%s)", resp.StatusCode, string(b))
	}
	resp = env.doReq(t, http.MethodPost, "/downloads/queue/clear", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /downloads/queue/clear = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodDelete, "/downloads/completed", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /downloads/completed = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodPost, "/downloads/resume", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /downloads/resume = %d", resp.StatusCode)
	}
}

func TestContract_Group5_FilesTracksLyricsTagsAndAudit(t *testing.T) {
	env := setupContractServer(t)

	// Seed track with embedded APIC cover for cover/tag/stream/audit checks.
	relTrack := "Daft Punk/Discovery/01. One More Time.mp3"
	absTrack, err := testkit.CreateDummyMP3WithTags(env.musicSb, relTrack, id3.TrackTags{
		Title:       "One More Time",
		Artist:      "Daft Punk",
		Album:       "Discovery",
		AlbumArtist: "Daft Punk",
		Year:        2001,
		Genre:       "Electronic",
		TrackNumber: 1,
		TrackTotal:  1,
		DiscNumber:  1,
		DiscTotal:   1,
	}, &id3.CoverInfo{MimeType: "image/jpeg", Data: []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}})
	if err != nil {
		t.Fatal(err)
	}
	coverAbs, err := env.musicSb.Resolve("Daft Punk/Discovery/cover.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(coverAbs, []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}, 0644); err != nil {
		t.Fatal(err)
	}
	if err := env.scanner.IndexFile(absTrack, relTrack); err != nil {
		t.Fatal(err)
	}

	tracks, _, err := env.fileManagerSvc.ListLibraryTracks(context.Background(), "", 10, 0)
	if err != nil || len(tracks) == 0 {
		t.Fatalf("failed to list seeded track: err=%v len=%d", err, len(tracks))
	}
	trackID := fmt.Sprintf("%d", tracks[0].ID)

	// 1. Files & Tracks transferred
	resp := env.doReq(t, http.MethodGet, "/files?path=../../etc", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /files traversal = %d, want 403", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/files", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /files = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/files/search?q=One", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /files/search = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/api/library/tracks?q=One&limit=10&offset=0", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/library/tracks = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/api/tracks/"+trackID+"/metadata", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tracks/{id}/metadata = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/api/tracks/"+trackID+"/cover", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tracks/{id}/cover = %d", resp.StatusCode)
	}

	// Range request on /api/tracks/{id}/stream -> 206 Partial Content
	req, _ := http.NewRequest(http.MethodGet, env.server.URL+"/api/tracks/"+trackID+"/stream", nil)
	req.Header.Set("Range", "bytes=0-15")
	req.AddCookie(env.adminCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("GET /api/tracks/{id}/stream Range = %d, want 206", resp.StatusCode)
	}

	// 2. Lyrics transferred
	resp = env.doReq(t, http.MethodGet, "/lyrics", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("GET /lyrics without path = %d ct=%q, want 400 text/plain", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	saveLyricsBody, _ := json.Marshal(map[string]string{
		"track_path": relTrack,
		"content":    "[00:01.00] One more time",
		"kind":       "lrc",
	})
	resp = env.doReq(t, http.MethodPost, "/lyrics", saveLyricsBody, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /lyrics = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/lyrics?path="+url.QueryEscape(relTrack), nil, env.adminCookie)
	var lyrResp struct {
		Kind   string `json:"kind"`
		Synced bool   `json:"synced"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&lyrResp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || lyrResp.Kind != "lrc" || !lyrResp.Synced {
		t.Fatalf("GET /lyrics = %d %+v", resp.StatusCode, lyrResp)
	}
	resp = env.doReq(t, http.MethodDelete, "/lyrics?path="+url.QueryEscape(relTrack), nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /lyrics = %d", resp.StatusCode)
	}

	// 3. Tags transferred
	resp = env.doReq(t, http.MethodGet, "/tags?path="+url.QueryEscape(relTrack), nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /tags = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/tags/cover?path="+url.QueryEscape(relTrack), nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /tags/cover = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodGet, "/tags/covers/search", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /tags/covers/search empty = %d", resp.StatusCode)
	}
	resp = env.doReq(t, http.MethodPost, "/tags/recognize-audio", []byte(`{}`), env.adminCookie)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"recognized":false`) {
		t.Fatalf("POST /tags/recognize-audio = %d (%s)", resp.StatusCode, string(b))
	}
	saveTagsPayload, _ := json.Marshal(map[string]any{
		"path": relTrack, "title": "One More Time", "artist": "Daft Punk", "album": "Discovery", "album_artist": "Daft Punk",
		"year": 2001, "genre": "Electronic", "track_number": 1, "track_total": 1, "disc_number": 1, "disc_total": 1,
	})
	resp = env.doReq(t, http.MethodPost, "/tags", saveTagsPayload, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /tags = %d", resp.StatusCode)
	}
	batchTagsPayload, _ := json.Marshal(map[string]any{
		"album":      map[string]any{"album_artist": "Daft Punk", "album": "Discovery", "year": 2001, "genre": "Electronic"},
		"tracks":     []map[string]any{{"path": relTrack, "title": "One More Time", "artist": "Daft Punk", "track_number": 1}},
		"source_dir": "Daft Punk/Discovery",
		"reorganize": false,
	})
	resp = env.doReq(t, http.MethodPut, "/tags/batch", batchTagsPayload, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /tags/batch = %d", resp.StatusCode)
	}

	// 4. Audit transferred endpoints smoke check
	for _, tc := range []struct {
		method string
		path   string
		body   []byte
	}{
		{http.MethodGet, "/files/audit/summary", nil},
		{http.MethodPost, "/files/audit/refresh", nil},
		{http.MethodGet, "/files/audit/invalid-paths", nil},
		{http.MethodGet, "/files/audit/duplicates", nil},
		{http.MethodGet, "/files/audit/missing-lyrics?limit=10", nil},
		{http.MethodGet, "/files/audit/missing-lyrics/progress", nil},
		{http.MethodGet, "/files/audit/missing-covers", nil},
		{http.MethodGet, "/files/audit/incomplete-albums", nil},
		{http.MethodGet, "/files/audit/incomplete-albums/catalog-match?path=" + url.QueryEscape("Daft Punk/Discovery"), nil},
		{http.MethodGet, "/files/audit/tag-issues?filter=all", nil},
	} {
		r := env.doReq(t, tc.method, tc.path, tc.body, env.adminCookie)
		rb, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d (%s)", tc.method, tc.path, r.StatusCode, string(rb))
		}
	}

	// Delete file check at end (nonexistent -> 404)
	resp = env.doReq(t, http.MethodDelete, "/files?path=does-not-exist.mp3", nil, env.adminCookie)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /files missing = %d, want 404", resp.StatusCode)
	}
}
