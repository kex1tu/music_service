package audit

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"testing"
	"time"

	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func TestBatchCoversSelectsAll1001MissingAlbums(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := t.Context()
	tx, err := env.DB.Conn().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO artists (id, name, clean_name) VALUES (1, 'Artist', 'artist')`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 1001; i++ {
		title := fmt.Sprintf("Album %04d", i)
		path := "Artist/" + title
		if _, err := tx.ExecContext(ctx, `INSERT INTO albums (id, artist_id, title, clean_title, folder_path, has_cover) VALUES (?, 1, ?, ?, ?, 0)`, i, title, title, path); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime) VALUES (?, ?, 1, 'Song', 'song', ?, 100, 1)`, i, i, path+"/song.mp3"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(env.DB.Conn())
	limited, err := repo.GetAlbumsMissingCovers(ctx, 1000)
	if err != nil || len(limited) != 1000 {
		t.Fatalf("limited selection: count=%d err=%v", len(limited), err)
	}
	all, err := repo.GetAlbumsMissingCovers(ctx, -1)
	if err != nil || len(all) != 1001 || all[1000].Path != "Artist/Album 1001" {
		t.Fatalf("unlimited selection: count=%d err=%v", len(all), err)
	}
	// No real provider and no physical files for this selection-only test.
	// Cancel immediately: processing 1001 paced lookups is not the invariant.
	svc := NewService(ServiceConfig{MusicSandbox: env.MusicSandbox, Repo: repo})
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Error(err)
		}
	})
	progress, err := svc.StartBatchCovers(ctx)
	if err != nil || progress.Total != 1001 {
		t.Fatalf("batch selection: progress=%+v err=%v", progress, err)
	}
	svc.CancelBatchCovers()
}

func TestBatchCoversReportsSidecarWriteFailure(t *testing.T) {
	env := testkit.NewEnv(t)
	bad := "Artist/Album/bad.mp3"
	good := "Artist/Album/good.mp3"
	badFull := env.CreateDummyMP3(bad, "Bad Song", "Artist", "Album")
	goodFull := env.CreateDummyMP3(good, "Good Song", "Artist", "Album")
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := index.ScanAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	resolve := func(rel string) string {
		t.Helper()
		full, err := env.MusicSandbox.Resolve(rel, false)
		if err != nil {
			t.Fatal(err)
		}
		return full
	}
	blocked := resolve("Artist/Album/bad.jpg")
	if err := os.Mkdir(blocked, 0755); err != nil {
		t.Fatal(err)
	}
	canary := resolve("Artist/Album/bad.jpg/canary.txt")
	if err := os.WriteFile(canary, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	const coverURL = "https://covers.example.invalid/test.jpg"
	env.MockHTTP.RegisterJSON("itunes.apple.com/search", http.StatusOK, map[string]any{"results": []map[string]any{{"trackName": "Song", "artistName": "Artist", "collectionName": "Album", "artworkUrl100": coverURL}}})
	env.MockHTTP.RegisterFixture(coverURL, http.StatusOK, "image/jpeg", jpg.Bytes())
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		Repo:         NewRepository(env.DB.Conn()),
		Scanner:      index,
		TrackIndex:   index,
		ITunes:       resolver.NewITunesClient(env.Client),
		HTTPClient:   env.Client,
	})
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Error(err)
		}
	})
	if progress, err := svc.StartBatchCovers(t.Context()); err != nil || progress.Total != 1 {
		t.Fatalf("start batch: progress=%+v err=%v", progress, err)
	}
	done := make(chan struct{})
	go func() { svc.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("cover worker did not finish")
	}
	if got := svc.GetBatchCoversProgress(); got.IsRunning || got.Total != 1 || got.Current != 1 || got.Found != 0 || got.Failed != 1 {
		t.Fatalf("partial sidecar failure was not reported: %+v", got)
	}
	if got, err := os.ReadFile(canary); err != nil || string(got) != "keep" {
		t.Fatalf("existing directory contents changed: %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(resolve("Artist/Album/good.jpg")); err != nil || !bytes.Equal(got, jpg.Bytes()) {
		t.Fatalf("successful track sidecar not preserved: bytes=%d err=%v", len(got), err)
	}
	if _, err := os.Stat(resolve("Artist/Album/cover.jpg")); !os.IsNotExist(err) {
		t.Fatalf("album cover must not be published as a full success: %v", err)
	}
	for _, track := range []struct{ full, rel, title string }{{badFull, bad, "Bad Song"}, {goodFull, good, "Good Song"}} {
		tags, err := id3.ReadTags(track.full, track.rel)
		if err != nil || tags.Title != track.title || tags.Artist != "Artist" || tags.Album != "Album" {
			t.Fatalf("track metadata corrupted: %+v err=%v", tags, err)
		}
	}
}
