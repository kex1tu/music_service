package db

import (
	"path/filepath"
	"testing"
)

func TestArtistIdentityLinksFutureReferences(t *testing.T) {
	ctx := t.Context()
	database, err := Open(filepath.Join(t.TempDir(), "identity.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()
	conn := database.Conn()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO tracked_artists(name, clean_name, auto_download)
		VALUES ('Future Artist', 'future artist', 1);
		INSERT INTO radar_releases(artist_name, clean_artist_name, title, clean_title, release_type, source_url, status)
		VALUES ('Future Artist', 'future artist', 'First Release', 'first release', 'album', 'catalog', 'new');
	`); err != nil { t.Fatal(err) }
	if _, err := conn.ExecContext(ctx, "INSERT INTO artists(id, name, clean_name) VALUES (101, 'Future Artist', 'future artist')"); err != nil { t.Fatal(err) }

	var trackedArtistID, radarArtistID int64
	if err := conn.QueryRowContext(ctx, "SELECT artist_id FROM tracked_artists WHERE name='Future Artist'").Scan(&trackedArtistID); err != nil { t.Fatal(err) }
	if err := conn.QueryRowContext(ctx, "SELECT artist_id FROM radar_release_artists WHERE credit_name='Future Artist'").Scan(&radarArtistID); err != nil { t.Fatal(err) }
	if trackedArtistID != 101 || radarArtistID != 101 { t.Fatalf("future references were not linked: tracked=%d radar=%d", trackedArtistID, radarArtistID) }

	if _, err := conn.ExecContext(ctx, "UPDATE artists SET name='Renamed Artist', clean_name='renamed artist' WHERE id=101"); err != nil { t.Fatal(err) }
	if got := libraryRowCount(t, conn, "SELECT COUNT(*) FROM radar_release_artists WHERE artist_id=101"); got != 1 {
		t.Fatalf("renaming artist lost its radar credit: %d", got)
	}
}
