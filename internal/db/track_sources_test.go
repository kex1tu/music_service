package db

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestCatalogHomonymsAndFallback(t *testing.T) {
	ctx := t.Context()
	database, err := Open(filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	mustReleaseSQL(t, database.conn, `
		INSERT INTO artists(id, name, clean_name, deezer_id) VALUES (1,'Twin','twin','111');
		INSERT INTO albums(id, artist_id, title, clean_title, folder_path) VALUES (1,1,'Release','release','Release');
		INSERT INTO tracks(album_id, artist_id, title, clean_title, track_number, disc_number, file_path, file_size, mtime)
			VALUES (1,1,'Same','same',1,1,'Release/CD1/01.mp3',1,0),
			       (1,1,'Same','same',1,2,'Release/CD2/01.mp3',1,0),
			       (1,1,'Same','same',1,2,'Release/CD2/duplicate.mp3',1,0);
	`)
	catalog := []CatalogTrack{
		{BackfillSelection: BackfillSelection{TrackPosition: ReleasePosition(1, 1)}, Title: "Same"},
		{BackfillSelection: BackfillSelection{TrackPosition: ReleasePosition(2, 1)}, Title: "Same", Artist: "Twin", DeezerArtistID: "222"},
	}
	present, err := VerifyCatalog(ctx, database.conn, 1, "77", catalog)
	if err != nil || len(present) != 1 || !present[ReleasePosition(1, 1)] {
		t.Fatalf("wrong present slots: %v, %v", present, err)
	}
	positions, err := ReleaseTracklist(ctx, database.conn, 1, false)
	if err != nil || len(positions) != 2 || positions[0].ArtistID != 1 || positions[1].ArtistID == 1 {
		t.Fatalf("wrong artist links: %v, %v", positions, err)
	}
	catalog[1].DeezerArtistID = ""
	catalog[1].Title = "Ignored"
	if _, err := VerifyCatalog(ctx, database.conn, 1, "77", catalog); !errors.Is(err, ErrAmbiguousArtist) {
		t.Fatalf("want ambiguity, got %v", err)
	}
	if got := libraryRowCount(t, database.conn, "SELECT COUNT(*) FROM release_tracklist WHERE title = 'Same'"); got != 2 {
		t.Fatalf("failed verification replaced snapshot: %d positions left", got)
	}
	if _, err := DeleteLibraryTracks(ctx, database.conn, "Release/CD1/01.mp3", false); err != nil {
		t.Fatal(err)
	}
	if got := libraryRowCount(t, database.conn, "SELECT COUNT(*) FROM release_tracklist WHERE is_present = 0"); got != 2 {
		t.Fatalf("expected 2 missing positions after deletion, got %d", got)
	}
}
