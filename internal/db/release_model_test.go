package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestVerifyCatalogKeepsSnapshotAndRollsBack(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "gaps.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mustReleaseSQL(t, db.conn, `
		INSERT INTO artists (id, name, clean_name) VALUES (1, 'Band', 'band');
		INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (1, 'Album', 'album', 1, 'Band/Album');
		INSERT INTO tracks (album_id, artist_id, title, clean_title, track_number, disc_number, duration, file_path, file_size, mtime)
		VALUES (1, 1, 'Intro', 'intro', 1, 2, 101, 'Band/Album/CD2/01.mp3', 1, 1);
		INSERT INTO release_tracklist (album_id, title, artist_id, artist_credit, disc_number, track_number)
		VALUES (1, 'Old title', 1, 'Band', 1, 1), (1, 'Intro', 1, 'Band', 2, 1);
		UPDATE albums SET catalog_checked_at = CURRENT_TIMESTAMP;
	`)
	first, second := ReleasePosition(1, 1), ReleasePosition(2, 1)
	catalog := []CatalogTrack{
		{BackfillSelection: BackfillSelection{TrackPosition: first, DeezerID: "2001"}, Title: "Intro", Artist: "Band", Duration: 100},
		{BackfillSelection: BackfillSelection{TrackPosition: second, DeezerID: "2002"}, Title: "Intro", Artist: "Band", Duration: 101},
	}
	mustReleaseSQL(t, db.conn, `CREATE TRIGGER refuse_verification BEFORE UPDATE OF expected_tracks_count ON albums
		BEGIN SELECT RAISE(ABORT, 'verification refused'); END`)
	if _, err := VerifyCatalog(ctx, db.conn, 1, "200", catalog); err == nil {
		t.Fatal("expected transaction failure")
	}
	var count int
	var title string
	if err := db.conn.QueryRow("SELECT count(*), min(CASE WHEN disc_number = 1 THEN title END) FROM release_tracklist").Scan(&count, &title); err != nil || count != 2 || title != "Old title" {
		t.Fatalf("failed verification changed gaps: count=%d title=%q err=%v", count, title, err)
	}
	mustReleaseSQL(t, db.conn, "DROP TRIGGER refuse_verification")
	mustReleaseSQL(t, db.conn, `INSERT INTO library_index_pending (target_path, source_path, source_is_staging, merge_into_target)
		VALUES ('Band/Album/CD1/01.mp3', 'job/converted/01.mp3', 1, 0)`)
	if _, err := VerifyCatalog(ctx, db.conn, 1, "200", catalog); !errors.Is(err, ErrCatalogAlbumChanged) {
		t.Fatalf("expected a conflict during pending import, got %v", err)
	}
	mustReleaseSQL(t, db.conn, "DELETE FROM library_index_pending")
	matches, err := VerifyCatalog(ctx, db.conn, 1, "200", catalog)
	if err != nil || len(matches) != 1 || matches[first] || !matches[second] {
		t.Fatalf("incorrect multidisc matches: %v, %v", matches, err)
	}
	var artistID int64
	var externalID string
	var expected, present, countPresent int
	err = db.conn.QueryRow(`SELECT r.artist_id, r.deezer_id, a.expected_tracks_count, a.present_tracks_count,
		(SELECT COUNT(*) FROM release_tracklist WHERE is_present = 1)
		FROM release_tracklist r JOIN albums a ON a.id=r.album_id WHERE r.is_present = 0`).
		Scan(&artistID, &externalID, &expected, &present, &countPresent)
	if err != nil || artistID != 1 || externalID != "2001" || expected != 2 || present != 1 || countPresent != 1 {
		t.Fatalf("tracklist or aggregates changed incorrectly: %d %q %d/%d %d %v", artistID, externalID, present, expected, countPresent, err)
	}
}

func TestRadarIdentityAndLibraryMatching(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "radar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mustReleaseSQL(t, db.conn, `
		INSERT INTO artists (id, name, clean_name) VALUES (1, 'Другой', 'другой'), (2, 'Первый', 'первый');
		INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (1, 'Singles', 'singles', 1, 'Singles');
		INSERT INTO tracks (album_id, artist_id, title, clean_title, file_path, file_size, mtime)
		VALUES (1, 1, 'Intro', 'intro', 'Singles/01.mp3', 1, 1);
	`)
	add := func(artist, kind, deezer, mb, status string) RadarReleaseEntity {
		t.Helper()
		r := RadarReleaseEntity{ArtistName: artist, Title: "Intro", ReleaseType: kind, DeezerID: deezer,
			MusicBrainzID: mb, Status: status, IsRadar: status == "new"}
		if err := db.UpsertRadarRelease(ctx, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	add("Первый", "album", "", "", "new")
	add("Второй", "album", "", "", "new")
	add("Первый", "single", "12", "", "new")
	add("Первый, Третий", "single", "12", "", "new")
	add("Первый", "single", "", "12", "new")
	add("Третий", "album", "13", "", "new")
	add("Третий", "album", "14", "", "new")
	add("Другой", "single", "", "", "new")
	ignored := add("Другой", "single", "15", "", "ignored")
	if updated := add("Другой", "single", "15", "", "new"); updated.ID != ignored.ID || updated.Status != "ignored" {
		t.Fatalf("refresh changed ignored release: %+v", updated)
	}
	if _, err := db.ReconcileAllRadarReleases(ctx); err != nil {
		t.Fatal(err)
	}
	feed, total, err := db.GetRadarFeed(ctx, "all", "", 30, 0)
	// The one local single was promoted to a catalog identity and explicitly ignored.
	if err != nil || total != 6 || len(feed) != 6 {
		t.Fatalf("unexpected radar feed: count=%d items=%+v err=%v", total, feed, err)
	}
	for _, query := range []string{"ПЕРВЫЙ", "первый"} {
		_, total, err = db.GetRadarFeed(ctx, "all", query, 30, 0)
		if err != nil || total != 3 {
			t.Fatalf("Unicode feed search %q: total=%d err=%v", query, total, err)
		}
	}
}

func mustReleaseSQL(t *testing.T, conn *sql.DB, query string) {
	t.Helper()
	if _, err := conn.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func TestUnicodeLibrarySearchFollowsRetag(t *testing.T) {
	ctx := t.Context()
	db, err := Open(filepath.Join(t.TempDir(), "search.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mustReleaseSQL(t, db.conn, `
		INSERT INTO artists (id, name, clean_name) VALUES (1, 'Ёлка', 'ёлка');
		INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (1, 'Концерт', 'концерт', 1, 'Live');
		INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime)
		VALUES (1, 1, 1, 'Песня', 'песня', 'Live/01.mp3', 1, 1);
	`)
	for _, query := range []string{"ПЕСНЯ", "песня"} {
		result, err := db.SearchLibrary(ctx, query, 10)
		if err != nil || len(result.Tracks) != 1 || result.Tracks[0].Title != "Песня" {
			t.Fatalf("Unicode search %q: %+v, %v", query, result, err)
		}
	}
	mustReleaseSQL(t, db.conn, "UPDATE tracks SET title = 'Съёмка', clean_title = 'съёмка' WHERE id = 1")
	result, err := db.SearchLibrary(ctx, "СЪЁМКА", 10)
	if err != nil || len(result.Tracks) != 1 || result.Tracks[0].Title != "Съёмка" {
		t.Fatalf("Unicode search after updating title: %+v, %v", result, err)
	}
}
