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
	"testing"

	"music-manager/internal/services/censorcheck"
)

func TestContract_Group3_AuditRouteOnlyAndAliases(t *testing.T) {
	env := setupContractServer(t)

	// Seed a track in MUSIC_DIR and index it
	relTrack := "AuditArtist/AuditAlbum/01. Audit Song.mp3"
	absTrack := createTestMP3File(t, env.musicSb, relTrack, "AuditArtist", "AuditAlbum", "Audit Song", 1)
	if err := env.scanner.IndexFile(absTrack, relTrack); err != nil {
		t.Fatal(err)
	}

	// 1. Unauthenticated -> 401 across all audit prefix groups
	for _, tc := range []struct{ method, path string }{
		{"GET", "/files/audit/summary"},
		{"GET", "/api/audit/summary"},
		{"GET", "/api/library/audit/summary"},
		{"POST", "/api/audit/refresh"},
		{"POST", "/api/library/audit/refresh"},
		{"GET", "/files/audit/search?q=Audit"},
		{"GET", "/api/audit/search?q=Audit"},
		{"GET", "/api/library/audit/search?q=Audit"},
		{"GET", "/files/audit/artist-conflicts"},
		{"POST", "/files/audit/artist-conflicts/resolve"},
		{"GET", "/api/audit/invalid-paths"},
		{"POST", "/api/audit/fix-path"},
		{"POST", "/api/audit/fix-all-paths"},
		{"POST", "/files/audit/reorganize"},
		{"POST", "/api/audit/reorganize"},
		{"POST", "/files/audit/normalize-navidrome"},
		{"POST", "/api/audit/normalize-navidrome"},
		{"GET", "/duplicates"},
		{"GET", "/api/duplicates"},
		{"GET", "/api/audit/duplicates"},
		{"POST", "/duplicates/fix"},
		{"POST", "/api/duplicates/fix"},
		{"POST", "/duplicates/fix-all"},
		{"POST", "/api/duplicates/fix-all"},
		{"POST", "/files/audit/duplicates/fix-all"},
		{"POST", "/api/audit/duplicates/fix-all"},
		{"POST", "/duplicates/resolve"},
		{"POST", "/api/duplicates/resolve"},
		{"POST", "/api/audit/duplicates/resolve"},
		{"GET", "/api/audit/missing-lyrics"},
		{"POST", "/api/audit/missing-lyrics/fetch-all"},
		{"GET", "/api/audit/missing-lyrics/progress"},
		{"GET", "/api/audit/missing-covers"},
		{"POST", "/files/audit/missing-covers/backfill"},
		{"POST", "/api/audit/missing-covers/backfill"},
		{"POST", "/backfill/covers"},
		{"POST", "/files/audit/missing-covers/backfill-all"},
		{"POST", "/api/audit/missing-covers/backfill-all"},
		{"POST", "/backfill/covers-all"},
		{"GET", "/files/audit/missing-covers/progress"},
		{"GET", "/api/audit/missing-covers/progress"},
		{"POST", "/files/audit/missing-covers/cancel"},
		{"POST", "/api/audit/missing-covers/cancel"},
		{"GET", "/files/audit/non-en-genres"},
		{"GET", "/api/audit/non-en-genres"},
		{"POST", "/files/audit/retag-genres"},
		{"POST", "/api/audit/retag-genres"},
		{"GET", "/api/audit/incomplete-albums"},
		{"GET", "/api/audit/incomplete-albums/catalog-match?path=x"},
		{"GET", "/files/audit/incomplete-albums/editor-data"},
		{"GET", "/files/audit/incomplete-albums/backfill-editor-data"},
		{"GET", "/api/audit/incomplete-albums/editor-data"},
		{"GET", "/backfill/editor-data"},
		{"POST", "/api/audit/incomplete-albums/download-missing"},
		{"POST", "/backfill/download-missing"},
		{"GET", "/tags/audit"},
		{"GET", "/api/audit/tag-issues"},
		{"POST", "/files/audit/tag-issues/fix"},
		{"POST", "/api/audit/tag-issues/fix"},
		{"POST", "/tags/audit/fix"},
		{"POST", "/tags/audit/fix-safe"},
		{"POST", "/api/audit/tag-issues/fix-safe"},
		{"POST", "/tags/audit/fix-selected"},
		{"POST", "/api/audit/tag-issues/fix-selected"},
		{"POST", "/tags/audit/fix-all"},
		{"POST", "/api/audit/tag-issues/fix-all"},
		{"GET", "/tags/audit/catalog-match"},
		{"GET", "/api/audit/tag-issues/catalog-match"},
		{"GET", "/files/audit/tag-issues/catalog-match-album?folder_path=x"},
		{"GET", "/api/audit/tag-issues/catalog-match-album?folder_path=x"},
		{"GET", "/tags/audit/catalog-match-album?folder_path=x"},
		{"POST", "/tags/audit/apply-catalog"},
		{"POST", "/api/audit/tag-issues/apply-catalog"},
		{"POST", "/files/audit/tag-issues/apply-catalog-album"},
		{"POST", "/api/audit/tag-issues/apply-catalog-album"},
		{"POST", "/tags/audit/apply-catalog-album"},
		{"GET", "/files/audit/censorship"},
		{"POST", "/files/audit/censorship"},
		{"GET", "/files/audit/censorship/r1/items"},
		{"POST", "/files/audit/censorship/r1/cancel"},
		{"POST", "/files/audit/censorship-items/1/decision"},
		{"POST", "/files/audit/censorship-items/1/relink"},
		{"GET", "/files/audit/censorship-items/1/audio"},
		{"HEAD", "/files/audit/censorship-items/1/audio"},
		{"HEAD", "/api/audit/censorship-items/1/audio"},
	} {
		r := env.doReq(t, tc.method, tc.path, nil, nil)
		r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth expected 401, got %d", tc.method, tc.path, r.StatusCode)
		}
	}

	// 2. Summary, Search, NonEnGenres, RetagGenres, NormalizeNavidrome, ArtistConflicts
	for _, p := range []string{"/files/audit/summary", "/api/audit/summary", "/api/library/audit/summary"} {
		r := env.doReq(t, "GET", p, nil, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.StatusCode)
		}
	}
	for _, p := range []string{"/files/audit/search?q=Audit", "/api/audit/search?q=Audit", "/api/library/audit/search?q=Audit"} {
		r := env.doReq(t, "GET", p, nil, env.adminCookie)
		var sr struct {
			Tracks []map[string]any `json:"tracks"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sr)
		r.Body.Close()
		if r.StatusCode != http.StatusOK || len(sr.Tracks) != 1 {
			t.Fatalf("GET %s expected 200 with 1 track, got %d %+v", p, r.StatusCode, sr)
		}
	}

	acResp := env.doReq(t, "GET", "/files/audit/artist-conflicts", nil, env.adminCookie)
	acResp.Body.Close()
	if acResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /files/audit/artist-conflicts expected 200, got %d", acResp.StatusCode)
	}
	acBad := env.doReq(t, "POST", "/files/audit/artist-conflicts/resolve", []byte(`{"path":"","artist_id":0}`), env.adminCookie)
	acBad.Body.Close()
	if acBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /files/audit/artist-conflicts/resolve invalid expected 400, got %d", acBad.StatusCode)
	}

	// 3. Genres, Navidrome, Duplicates, Covers progress/cancel, BackfillEditorData
	for _, tc := range []struct {
		method, path string
		body         []byte
		wantCode     int
	}{
		{"GET", "/files/audit/non-en-genres", nil, 200},
		{"GET", "/api/audit/non-en-genres", nil, 200},
		{"POST", "/files/audit/retag-genres", nil, 200},
		{"POST", "/api/audit/retag-genres", nil, 200},
		{"POST", "/files/audit/normalize-navidrome", nil, 200},
		{"POST", "/api/audit/normalize-navidrome", nil, 200},
		{"GET", "/duplicates", nil, 200},
		{"GET", "/api/duplicates", nil, 200},
		{"POST", "/duplicates/fix-all", nil, 200},
		{"POST", "/api/duplicates/fix-all", nil, 200},
		{"POST", "/duplicates/resolve", []byte(`{"group_key":"none"}`), 200},
		{"POST", "/api/audit/duplicates/resolve", []byte(`{"group_key":"none"}`), 200},
		{"POST", "/backfill/covers", []byte(`{}`), 400},
		{"POST", "/api/audit/missing-covers/backfill", []byte(`{"folder_path":"../../etc"}`), 404},
		{"POST", "/api/audit/missing-covers/backfill", []byte(`{"folder_path":"missing/dir"}`), 404},
		{"GET", "/files/audit/missing-covers/progress", nil, 200},
		{"GET", "/api/audit/missing-covers/progress", nil, 200},
		{"POST", "/files/audit/missing-covers/cancel", nil, 200},
		{"POST", "/api/audit/missing-covers/cancel", nil, 200},
		{"GET", "/files/audit/incomplete-albums/editor-data?path=AuditArtist/AuditAlbum", nil, 200},
		{"GET", "/files/audit/incomplete-albums/backfill-editor-data?path=AuditArtist/AuditAlbum", nil, 200},
		{"GET", "/api/audit/incomplete-albums/editor-data?path=AuditArtist/AuditAlbum", nil, 200},
		{"GET", "/backfill/editor-data?path=AuditArtist/AuditAlbum", nil, 200},
	} {
		r := env.doReq(t, tc.method, tc.path, tc.body, env.adminCookie)
		r.Body.Close()
		if r.StatusCode != tc.wantCode {
			t.Fatalf("%s %s expected %d, got %d", tc.method, tc.path, tc.wantCode, r.StatusCode)
		}
	}

	// 4. TagIssues Fix (400/403/404/200), CatalogMatchAlbum (400/404), ApplyCatalogAlbum (400/200)
	for i, p := range []string{"/files/audit/tag-issues/fix", "/api/audit/tag-issues/fix", "/tags/audit/fix"} {
		bad := env.doReq(t, "POST", p, []byte(`{"path":"../../etc/passwd"}`), env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusForbidden {
			t.Fatalf("POST %s traversal expected 403, got %d", p, bad.StatusCode)
		}
		nf := env.doReq(t, "POST", p, []byte(`{"path":"missing.mp3"}`), env.adminCookie)
		nf.Body.Close()
		if nf.StatusCode != http.StatusNotFound {
			t.Fatalf("POST %s missing expected 404, got %d", p, nf.StatusCode)
		}
		payload := map[string]any{"path": relTrack, "title": "Audit Song Fixed", "artist": "AuditArtist", "album": "AuditAlbum", "year": 2026}
		{
			unversioned, _ := json.Marshal(payload)
			rejected := env.doReq(t, "POST", p, unversioned, env.adminCookie)
			rejected.Body.Close()
			if rejected.StatusCode != http.StatusConflict {
				t.Fatalf("POST %s missing version expected 409, got %d", p, rejected.StatusCode)
			}
			match := env.doReq(t, "GET", "/api/audit/tag-issues/catalog-match?path="+url.QueryEscape(relTrack), nil, env.adminCookie)
			var proposal struct {
				TagVersion string `json:"tag_version"`
			}
			err := json.NewDecoder(match.Body).Decode(&proposal)
			match.Body.Close()
			if match.StatusCode != http.StatusOK || err != nil || proposal.TagVersion == "" {
				t.Fatalf("GET catalog-match missing current tag version: %d %v", match.StatusCode, err)
			}
			payload["expected_version"] = proposal.TagVersion
			payload["title"] = fmt.Sprintf("Audit Song Fixed %d", i)
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		ok := env.doReq(t, "POST", p, body, env.adminCookie)
		ok.Body.Close()
		if ok.StatusCode != http.StatusOK {
			t.Fatalf("POST %s valid expected 200, got %d", p, ok.StatusCode)
		}
		{
			stale := env.doReq(t, "POST", p, body, env.adminCookie)
			stale.Body.Close()
			if stale.StatusCode != http.StatusConflict {
				t.Fatalf("POST %s stale expected 409, got %d", p, stale.StatusCode)
			}
		}
	}

	for _, p := range []string{"/files/audit/tag-issues/catalog-match-album", "/api/audit/tag-issues/catalog-match-album", "/tags/audit/catalog-match-album"} {
		bad := env.doReq(t, "GET", p, nil, env.adminCookie)
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s missing folder_path expected 400, got %d", p, bad.StatusCode)
		}
		trav := env.doReq(t, "GET", p+"?folder_path=../../etc", nil, env.adminCookie)
		trav.Body.Close()
		if trav.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s traversal expected 404, got %d", p, trav.StatusCode)
		}
		nf := env.doReq(t, "GET", p+"?folder_path=NoSuch/Dir", nil, env.adminCookie)
		nf.Body.Close()
		if nf.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s missing folder expected 404, got %d", p, nf.StatusCode)
		}
	}

	for _, p := range []string{"/files/audit/tag-issues/apply-catalog-album", "/api/audit/tag-issues/apply-catalog-album", "/tags/audit/apply-catalog-album"} {
		match := env.doReq(t, "GET", "/api/audit/tag-issues/catalog-match?path="+url.QueryEscape(relTrack), nil, env.adminCookie)
		var proposal struct { TagVersion string `json:"tag_version"` }
		err := json.NewDecoder(match.Body).Decode(&proposal)
		match.Body.Close()
		if err != nil || proposal.TagVersion == "" { t.Fatalf("missing version: %v", err) }
		applyPayload, _ := json.Marshal(map[string]any{
		"folder_path":  "AuditArtist/AuditAlbum",
		"album":        "AuditAlbum",
		"album_artist": "AuditArtist",
		"tracks": []map[string]any{
			{"path": relTrack, "expected_version": proposal.TagVersion, "title": "Audit Song Catalog", "artist": "AuditArtist", "track_number": 1},
		},
		})
		ok := env.doReq(t, "POST", p, applyPayload, env.adminCookie)
		var result struct { Success bool `json:"success"`; FixedCount int `json:"fixed_count"` }
		err = json.NewDecoder(ok.Body).Decode(&result)
		ok.Body.Close()
		if ok.StatusCode != http.StatusOK || err != nil || !result.Success || result.FixedCount != 1 {
			t.Fatalf("POST %s expected one successful update, got %d %+v %v", p, ok.StatusCode, result, err)
		}
	}

	// 5. Censorship HEAD /api/audit/censorship-items/{itemID}/audio and /files/audit/censorship-items/{itemID}/audio
	f, err := os.Open(filepath.Join(env.cfg.MusicDir, relTrack))
	if err != nil {
		t.Fatal(err)
	}
	audioHash, err := censorcheck.AudioDigest(context.Background(), f)
	f.Close()
	if err != nil {
		t.Fatalf("AudioDigest failed: %v", err)
	}

	if _, err := env.database.Conn().Exec(`INSERT INTO censorship_runs (id, state, provider, options_json) VALUES ('run-1', 'done', 'local', '{}')`); err != nil {
		t.Fatal(err)
	}
	resJSON, _ := json.Marshal(map[string]any{"audio_hash": audioHash, "verdict": "checked_words_preserved"})
	insRes, err := env.database.Conn().Exec(`INSERT INTO censorship_items (run_id, file_path, state, result_json) VALUES ('run-1', ?, 'done', ?)`, relTrack, string(resJSON))
	if err != nil {
		t.Fatal(err)
	}
	itemID, _ := insRes.LastInsertId()

	for _, p := range []string{
		fmt.Sprintf("/api/audit/censorship-items/%d/audio", itemID),
		fmt.Sprintf("/files/audit/censorship-items/%d/audio", itemID),
	} {
		headResp := env.doReq(t, "HEAD", p, nil, env.adminCookie)
		headBytes, _ := io.ReadAll(headResp.Body)
		headResp.Body.Close()
		if headResp.StatusCode != http.StatusOK || len(headBytes) != 0 || headResp.Header.Get("Content-Type") != "audio/mpeg" {
			t.Fatalf("HEAD %s expected 200 audio/mpeg empty body, got %d len=%d ct=%q", p, headResp.StatusCode, len(headBytes), headResp.Header.Get("Content-Type"))
		}
	}
}
