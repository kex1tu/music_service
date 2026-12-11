package filemanager_test

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/features/audit"
	"music-manager/internal/features/filemanager"
	"music-manager/internal/id3"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func seedAlbumCoverState(t *testing.T, env *testkit.TestEnv, embedded bool, savedCover string) {
	t.Helper()
	trackPath := "Artist/Album/01. Song.mp3"
	env.CreateDummyMP3(trackPath, "Song", "Artist", "Album")
	if savedCover != "" {
		env.CreateDummyFile(env.MusicSandbox, savedCover, []byte("synthetic album cover"))
	}
	if _, err := env.DB.Conn().Exec("INSERT INTO artists(id, name, clean_name) VALUES (11, 'Artist', 'artist')"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Conn().Exec(`
		INSERT INTO albums(id, artist_id, title, clean_title, folder_path, cover_path, cover_mime, has_cover)
		VALUES (21, 11, 'Album', 'album', 'Artist/Album', NULLIF(?, ''), 'image/jpeg', 1)`, savedCover); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Conn().Exec(`
		INSERT INTO tracks(id, album_id, artist_id, title, clean_title, file_path, file_size, mtime, has_embedded_cover)
		VALUES (31, 21, 11, 'Song', 'song', ?, 1, 0, ?)`, trackPath, embedded); err != nil {
		t.Fatal(err)
	}
}

func readAlbumCoverState(t *testing.T, env *testkit.TestEnv) (string, string, bool) {
	t.Helper()
	var coverPath, coverMime sql.NullString
	var hasCover bool
	err := env.DB.Conn().QueryRow(`
		SELECT cover_path, cover_mime, has_cover FROM albums WHERE folder_path = 'Artist/Album'
	`).Scan(&coverPath, &coverMime, &hasCover)
	if err != nil {
		t.Fatal(err)
	}
	return coverPath.String, coverMime.String, hasCover
}

func assertAlbumCoverFileMissing(t *testing.T, env *testkit.TestEnv, relPath string) {
	t.Helper()
	fullPath, err := env.MusicSandbox.Resolve(relPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := safefs.Lstat(fullPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %q to be absent, got %v", relPath, err)
	}
}


func createScannedAlbumCoverFixture(t *testing.T, env *testkit.TestEnv, embedded, sidecar bool) *scanner.Scanner {
	t.Helper()
	trackPath := "Artist/Album/01. Song.mp3"
	tags := id3.TrackTags{
		Title: "Song", Artist: "Artist", Album: "Album", AlbumArtist: "Artist",
		TrackNumber: 1, TrackTotal: 1, DiscNumber: 1, DiscTotal: 1, Year: 2026,
	}
	var embeddedCover *id3.CoverInfo
	if embedded {
		embeddedCover = &id3.CoverInfo{
			MimeType: "image/jpeg",
			Data:     []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x01, 0x00, 0x48, 0x00, 0x48, 0x00, 0x00, 0xff, 0xd9},
		}
	}
	env.CreateDummyMP3WithTags(trackPath, tags, embeddedCover)
	if sidecar {
		env.CreateDummyFile(env.MusicSandbox, "Artist/Album/cover.jpg", []byte("synthetic album cover"))
	}
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	count, err := index.ScanAll(t.Context())
	if err != nil || count != 1 {
		t.Fatalf("initial library scan: count=%d err=%v", count, err)
	}
	return index
}

func TestScannerAuditAndFileManagerAgreeOnAlbumCoverStates(t *testing.T) {
	for _, tc := range []struct {
		name     string
		embedded bool
		sidecar  bool
		want     bool
	}{
		{name: "sidecar only", sidecar: true, want: true},
		{name: "embedded only", embedded: true, want: true},
		{name: "both", embedded: true, sidecar: true, want: true},
		{name: "no covers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, mod := setupFileManagerEnv(t)
			createScannedAlbumCoverFixture(t, env, tc.embedded, tc.sidecar)

			coverPath, _, hasCover := readAlbumCoverState(t, env)
			wantPath := ""
			if tc.sidecar {
				wantPath = "Artist/Album/cover.jpg"
			}
			if coverPath != wantPath || hasCover != tc.want {
				t.Fatalf("scanner aggregate: path=%q hasCover=%v; want path=%q hasCover=%v", coverPath, hasCover, wantPath, tc.want)
			}
			var hasEmbedded bool
			if err := env.DB.Conn().QueryRow("SELECT has_embedded_cover FROM tracks WHERE file_path = ?", "Artist/Album/01. Song.mp3").Scan(&hasEmbedded); err != nil {
				t.Fatal(err)
			}
			if hasEmbedded != tc.embedded {
				t.Fatalf("embedded flag=%v; want %v", hasEmbedded, tc.embedded)
			}

			repo := audit.NewRepository(env.DB.Conn())
			summary, err := repo.GetAuditSummary(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			missing, err := repo.GetAlbumsMissingCovers(t.Context(), 100)
			if err != nil {
				t.Fatal(err)
			}
			wantMissing := 0
			if !tc.want {
				wantMissing = 1
			}
			if summary.MissingCoversCount != wantMissing || len(missing) != wantMissing {
				t.Fatalf("audit summary/list disagree: summary=%d list=%d; want=%d", summary.MissingCoversCount, len(missing), wantMissing)
			}

			listing, err := mod.Service().ListFiles(t.Context(), "Artist/Album", false)
			if err != nil {
				t.Fatal(err)
			}
			trackFound := false
			for _, item := range listing.Items {
				if item.Path == "Artist/Album/01. Song.mp3" {
					trackFound = true
					if item.HasCover != tc.want {
						t.Fatalf("FileManager track cover=%v; want %v", item.HasCover, tc.want)
					}
				}
			}
			if !trackFound {
				t.Fatalf("FileManager did not list indexed track: %+v", listing.Items)
			}
		})
	}
}

func TestDeleteAlbumSidecarRepeatedDeleteAndRescanPreserveEmbeddedCover(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	index := createScannedAlbumCoverFixture(t, env, true, true)

	if _, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpg"); err != nil {
		t.Fatal(err)
	}
	coverPath, _, hasCover := readAlbumCoverState(t, env)
	if coverPath != "" || !hasCover {
		t.Fatalf("sidecar deletion lost embedded cover: path=%q hasCover=%v", coverPath, hasCover)
	}

	if result, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpg"); !errors.Is(err, filemanager.ErrFileNotFound) || result != nil {
		t.Fatalf("repeated deletion should report not found: result=%+v err=%v", result, err)
	}
	coverPath, _, hasCover = readAlbumCoverState(t, env)
	if coverPath != "" || !hasCover {
		t.Fatalf("repeated deletion changed embedded cover state: path=%q hasCover=%v", coverPath, hasCover)
	}

	count, err := index.ScanAll(t.Context())
	if err != nil || count != 1 {
		t.Fatalf("rescan after deletion: count=%d err=%v", count, err)
	}
	coverPath, _, hasCover = readAlbumCoverState(t, env)
	if coverPath != "" || !hasCover {
		t.Fatalf("rescan lost embedded cover: path=%q hasCover=%v", coverPath, hasCover)
	}
	repo := audit.NewRepository(env.DB.Conn())
	summary, err := repo.GetAuditSummary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	missing, err := repo.GetAlbumsMissingCovers(t.Context(), 100)
	if err != nil || summary.MissingCoversCount != 0 || len(missing) != 0 {
		t.Fatalf("audit after rescan reports missing cover: summary=%+v list=%+v err=%v", summary, missing, err)
	}
	listing, err := mod.Service().ListFiles(t.Context(), "Artist/Album", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Items) != 1 || !listing.Items[0].HasCover {
		t.Fatalf("FileManager after rescan lost embedded cover: %+v", listing.Items)
	}
}

func TestDeleteAlbumSidecarRetainsEmbeddedCover(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	seedAlbumCoverState(t, env, true, "Artist/Album/cover.jpg")

	result, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpg")
	if err != nil || result == nil || !result.Success {
		t.Fatalf("delete sidecar: result=%+v err=%v", result, err)
	}
	assertAlbumCoverFileMissing(t, env, "Artist/Album/cover.jpg")
	coverPath, coverMime, hasCover := readAlbumCoverState(t, env)
	if coverPath != "" || coverMime != "" || !hasCover {
		t.Fatalf("embedded cover aggregate lost: path=%q mime=%q hasCover=%v", coverPath, coverMime, hasCover)
	}

	missing, err := audit.NewRepository(env.DB.Conn()).GetAlbumsMissingCovers(t.Context(), 100)
	if err != nil || len(missing) != 0 {
		t.Fatalf("audit reports embedded-cover album as missing: %+v err=%v", missing, err)
	}
	listing, err := mod.Service().ListFiles(t.Context(), "Artist/Album", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Items) != 1 || !listing.Items[0].HasCover {
		t.Fatalf("FileManager disagrees with album aggregate: %+v", listing.Items)
	}
}

func TestDeleteAlbumSidecarFallsBackToRemainingCover(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	seedAlbumCoverState(t, env, false, "Artist/Album/cover.jpg")
	env.CreateDummyFile(env.MusicSandbox, "Artist/Album/folder.png", []byte("alternate cover"))

	if _, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpg"); err != nil {
		t.Fatal(err)
	}
	coverPath, coverMime, hasCover := readAlbumCoverState(t, env)
	if coverPath != "Artist/Album/folder.png" || coverMime != "image/png" || !hasCover {
		t.Fatalf("remaining sidecar not selected: path=%q mime=%q hasCover=%v", coverPath, coverMime, hasCover)
	}
	missing, err := audit.NewRepository(env.DB.Conn()).GetAlbumsMissingCovers(t.Context(), 100)
	if err != nil || len(missing) != 0 {
		t.Fatalf("audit disagrees with remaining sidecar: %+v err=%v", missing, err)
	}
}

func TestDeleteLastAlbumSidecarClearsCoverWithoutEmbeddedArt(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	seedAlbumCoverState(t, env, false, "Artist/Album/cover.jpeg")

	if _, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpeg"); err != nil {
		t.Fatal(err)
	}
	coverPath, coverMime, hasCover := readAlbumCoverState(t, env)
	if coverPath != "" || coverMime != "" || hasCover {
		t.Fatalf("deleted last cover remains indexed: path=%q mime=%q hasCover=%v", coverPath, coverMime, hasCover)
	}
	missing, err := audit.NewRepository(env.DB.Conn()).GetAlbumsMissingCovers(t.Context(), 100)
	if err != nil || len(missing) != 1 || missing[0].Path != "Artist/Album" {
		t.Fatalf("audit does not report missing cover: %+v err=%v", missing, err)
	}
}

func TestDeleteTrackArtworkDoesNotClearAlbumCover(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	seedAlbumCoverState(t, env, false, "Artist/Album/cover.jpg")
	env.CreateDummyFile(env.MusicSandbox, "Artist/Album/01. Song.jpg", []byte("track artwork"))

	if _, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/01. Song.jpg"); err != nil {
		t.Fatal(err)
	}
	coverPath, coverMime, hasCover := readAlbumCoverState(t, env)
	if coverPath != "Artist/Album/cover.jpg" || coverMime != "image/jpeg" || !hasCover {
		t.Fatalf("deleting track artwork cleared album cover: path=%q mime=%q hasCover=%v", coverPath, coverMime, hasCover)
	}
}

func TestDeleteAlbumSidecarReportsDatabaseFailure(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	seedAlbumCoverState(t, env, true, "Artist/Album/cover.jpg")
	if _, err := env.DB.Conn().Exec(`
		CREATE TRIGGER reject_album_cover_update
		BEFORE UPDATE OF cover_path ON albums
		BEGIN SELECT RAISE(ABORT, 'cover update blocked'); END;`); err != nil {
		t.Fatal(err)
	}

	result, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpg")
	if err == nil || result != nil {
		t.Fatalf("database failure was reported as success: result=%+v err=%v", result, err)
	}
	assertAlbumCoverFileMissing(t, env, "Artist/Album/cover.jpg")
	coverPath, _, hasCover := readAlbumCoverState(t, env)
	if coverPath != "Artist/Album/cover.jpg" || !hasCover {
		t.Fatalf("failed transaction partially changed database: path=%q hasCover=%v", coverPath, hasCover)
	}
}

func TestDeleteAlbumSidecarRejectsDirectoryWithoutChangingIndex(t *testing.T) {
	env, mod := setupFileManagerEnv(t)
	seedAlbumCoverState(t, env, false, "")
	coverDir, err := env.MusicSandbox.Resolve("Artist/Album/cover.jpg", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.MkdirAll(coverDir, 0755); err != nil {
		t.Fatal(err)
	}

	result, err := mod.Service().DeleteFile(t.Context(), "Artist/Album/cover.jpg")
	if !errors.Is(err, filemanager.ErrInvalidPath) || result != nil {
		t.Fatalf("directory deletion result=%+v err=%v", result, err)
	}
	_, _, hasCover := readAlbumCoverState(t, env)
	if !hasCover {
		t.Fatal("filesystem rejection changed album cover state")
	}
}
