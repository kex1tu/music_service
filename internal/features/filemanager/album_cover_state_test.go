package filemanager_test

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/features/audit"
	"music-manager/internal/features/filemanager"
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
		SELECT cover_path, cover_mime, has_cover FROM albums WHERE id = 21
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
