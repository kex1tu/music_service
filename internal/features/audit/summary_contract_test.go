package audit_test

import (
	"fmt"
	"net/http"
	"testing"

	"music-manager/internal/features/audit"
)

func TestAuditSummaryEmptyLibrary(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	var summary audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &summary)
	if summary != (audit.AuditSummary{}) {
		t.Fatalf("empty library summary: %+v", summary)
	}
	var albums audit.IncompleteAlbumsResponse
	env.DecodeJSON(env.Get("/api/audit/incomplete-albums?offset=100"), &albums)
	if albums.TotalIncompleteAlbums != 0 || len(albums.Albums) != 0 {
		t.Fatalf("empty library albums: %+v", albums)
	}
	if resp := env.Get("/api/audit/incomplete-albums?limit=0"); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid limit status: %d", resp.StatusCode)
	}
}

func TestAuditSummaryCountsMatchListsAndPages(t *testing.T) {
	env, mod, _ := setupAuditTest(t)
	db := env.DB.Conn()
	if _, err := db.Exec(`INSERT INTO artists (id, name, clean_name) VALUES (1, 'Artist', 'artist')`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 101; i++ {
		if _, err := db.Exec(`INSERT INTO albums (id, artist_id, title, clean_title, folder_path, has_cover, is_complete) VALUES (?, 1, ?, ?, ?, 0, 0)`, i, fmt.Sprintf("Album %03d", i), fmt.Sprintf("album %03d", i), fmt.Sprintf("Artist/Album %03d", i)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime) VALUES (?, ?, 1, 'Song', 'song', ?, 100, 1)`, i, i, fmt.Sprintf("Artist/Album %03d/song.mp3", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime) VALUES (102, 1, 1, 'Song', 'song', 'Artist/Album 001/song-copy.mp3', 100, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO genres (id, name, is_valid_en) VALUES (1, 'Русский рок', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO track_genres (track_id, genre_id) VALUES (1, 1), (2, 1)`); err != nil {
		t.Fatal(err)
	}
	var summary audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &summary)
	if summary.TotalTracks != 102 || summary.MissingLyricsCount != 102 || summary.MissingCoversCount != 101 || summary.DuplicatesCount != 1 || summary.IncompleteAlbumsCount != 101 || summary.NonEnGenresCount != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	var lyrics []audit.MissingLyricsItem
	env.DecodeJSON(env.Get("/api/audit/missing-lyrics?limit=200"), &lyrics)
	var covers []audit.MissingCoverItem
	env.DecodeJSON(env.Get("/api/audit/missing-covers?limit=200"), &covers)
	if len(lyrics) != summary.MissingLyricsCount || len(covers) != summary.MissingCoversCount {
		t.Fatalf("list counts differ: lyrics=%d covers=%d summary=%+v", len(lyrics), len(covers), summary)
	}
	var first, second audit.IncompleteAlbumsResponse
	env.DecodeJSON(env.Get("/api/audit/incomplete-albums?limit=100"), &first)
	env.DecodeJSON(env.Get("/api/audit/incomplete-albums?limit=100&offset=100"), &second)
	if first.TotalIncompleteAlbums != 101 || len(first.Albums) != 100 || second.TotalIncompleteAlbums != 101 || len(second.Albums) != 1 || first.Albums[0].Path == second.Albums[0].Path {
		t.Fatalf("incorrect pagination: first=%d/%d second=%d/%d", len(first.Albums), first.TotalIncompleteAlbums, len(second.Albums), second.TotalIncompleteAlbums)
	}
	if _, err := db.Exec(`UPDATE albums SET has_cover = 1, catalog_checked_at = CURRENT_TIMESTAMP, is_complete = 1 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE tracks SET lyrics_status = 'lrc' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM track_genres WHERE track_id = 1`); err != nil {
		t.Fatal(err)
	}
	// Direct SQL writes simulate external index changes; cached reads may
	// lag until expiry. Explicit invalidation models an audit mutation.
	var cached audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &cached)
	if cached != summary {
		t.Fatalf("warm summary changed before invalidation: %+v", cached)
	}
	mod.Service().InvalidateSummary()
	env.DecodeJSON(env.Get("/api/audit/summary"), &summary)
	if summary.MissingLyricsCount != 101 || summary.MissingCoversCount != 100 || summary.IncompleteAlbumsCount != 100 || summary.NonEnGenresCount != 1 {
		t.Fatalf("summary after resolved issues: %+v", summary)
	}
	env.DecodeJSON(env.Get("/api/audit/incomplete-albums?limit=100"), &first)
	if first.TotalIncompleteAlbums != summary.IncompleteAlbumsCount || len(first.Albums) != summary.IncompleteAlbumsCount {
		t.Fatalf("resolved albums differ: %d/%d vs %d", len(first.Albums), first.TotalIncompleteAlbums, summary.IncompleteAlbumsCount)
	}
}
