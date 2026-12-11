package audit_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"music-manager/internal/features/audit"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/resolver"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

// Delay entry to the shared scanner mutation after the caller has collected
// its initial evidence. The other writers can complete before it proceeds.
type gatedCoverTagChanger struct {
	organizer.TrackChanger
	entered chan struct{}
	release chan struct{}
}

func (c gatedCoverTagChanger) ChangeTrack(ctx context.Context, source, target string, merged bool, change func() error) error {
	close(c.entered)
	select {
	case <-c.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return c.TrackChanger.ChangeTrack(ctx, source, target, merged, change)
}

func TestNavidromeCoverAndEditorPreserveConcurrentMP3Changes(t *testing.T) {
	for _, delayed := range []string{"navidrome", "cover"} {
		t.Run(delayed, func(t *testing.T) {
			env := testkit.NewEnv(t)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			const rel = "Artist/Album/01. Song.mp3"
			full := env.CreateDummyMP3(rel, "Great Song (feat. Collaborator)", "Artist", "Album")
			tags, err := id3.ReadTags(full, rel)
			if err != nil {
				t.Fatal(err)
			}
			tags.Title = "Great Song (feat. Collaborator)"
			tags.Genre = "Rock"
			if err := id3.WriteTags(full, *tags, nil); err != nil {
				t.Fatal(err)
			}
			resolve := func(rel string) string {
				t.Helper()
				path, err := env.MusicSandbox.Resolve(rel, false)
				if err != nil {
					t.Fatal(err)
				}
				return path
			}
			lyricsPath := resolve("Artist/Album/01. Song.lrc")
			if err := os.WriteFile(lyricsPath, []byte("[00:00.00]lyrics"), 0600); err != nil {
				t.Fatal(err)
			}
			audio := func() []byte {
				t.Helper()
				data, err := os.ReadFile(full)
				if err != nil {
					t.Fatal(err)
				}
				if len(data) < 10 || string(data[:3]) != "ID3" {
					t.Fatal("invalid ID3 fixture")
				}
				size := int(data[6])<<21 | int(data[7])<<14 | int(data[8])<<7 | int(data[9])
				if 10+size > len(data) {
					t.Fatal("invalid ID3 length")
				}
				return data[10+size:]
			}
			before := audio()
			index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
			if _, err := index.ScanAll(ctx); err != nil {
				t.Fatal(err)
			}
			var jpg bytes.Buffer
			if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
				t.Fatal(err)
			}
			const coverURL = "https://covers.example.invalid/race.jpg"
			env.MockHTTP.RegisterJSON("itunes.apple.com/search", http.StatusOK, map[string]any{
				"results": []map[string]any{{"trackName": "Song", "artistName": "Artist", "collectionName": "Album", "artworkUrl100": coverURL}},
			})
			env.MockHTTP.RegisterFixture(coverURL, http.StatusOK, "image/jpeg", jpg.Bytes())

			entered, release := make(chan struct{}), make(chan struct{})
			gate := gatedCoverTagChanger{TrackChanger: index, entered: entered, release: release}
			var normalizeIndex, coverIndex organizer.TrackChanger = index, index
			if delayed == "navidrome" {
				normalizeIndex = gate
			} else {
				coverIndex = gate
			}
			org := organizer.NewService(env.MusicSandbox, env.MusicSandbox)
			org.SetTrackChanger(normalizeIndex)
			service := audit.NewService(audit.ServiceConfig{
				MusicSandbox: env.MusicSandbox,
				Repo:         audit.NewRepository(env.DB.Conn()),
				DB:           env.DB.Conn(),
				Scanner:      index,
				TrackIndex:   coverIndex,
				ITunes:       resolver.NewITunesClient(env.Client),
				HTTPClient:   env.Client,
			})
			defer service.Close()
			normalize := func() error {
				report, err := org.NormalizeNavidromeLibrary(ctx, nil)
				if err == nil && (report == nil || report.TagsNormalized != 1) {
					return fmt.Errorf("unexpected normalization report: %+v", report)
				}
				return err
			}
			cover := func() error {
				result, err := service.BackfillAlbumCover(ctx, "Artist/Album", 0)
				if err == nil && (result == nil || !result.Success || result.TracksUpdated != 1) {
					return fmt.Errorf("unexpected cover result: %+v", result)
				}
				return err
			}
			first, other := normalize, cover
			if delayed == "cover" {
				first, other = cover, normalize
			}
			done := make(chan struct{})
			var delayedErr error
			go func() {
				defer close(done)
				delayedErr = first()
			}()
			defer func() {
				cancel()
				<-done
			}()
			select {
			case <-entered:
			case <-done:
				t.Fatalf("writer exited before mutation barrier: %v", delayedErr)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if err := other(); err != nil {
				t.Fatal(err)
			}
			// A third writer changes unrelated fields while the delayed
			// operation still holds its earlier read/selection.
			if err := index.ChangeTrack(ctx, full, full, false, func() error {
				current, err := id3.ReadTags(full, rel)
				if err != nil {
					return err
				}
				current.Title = strings.Replace(current.Title, "Great Song", "Edited Song", 1)
				current.Artist = id3.FormatMultiValue(append(id3.ParseMultiValue(current.Artist), "EditorGuest"))
				current.Genre = "Jazz\x00Blues"
				return id3.WriteTags(full, *current, nil)
			}); err != nil {
				t.Fatal(err)
			}
			close(release)
			select {
			case <-done:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if delayedErr != nil {
				t.Fatal(delayedErr)
			}
			current, err := id3.ReadTags(full, rel)
			if err != nil {
				t.Fatal(err)
			}
			artists := map[string]bool{}
			for _, artist := range id3.ParseMultiValue(current.Artist) {
				artists[artist] = true
			}
			genres := map[string]bool{}
			for _, genre := range id3.ParseGenres(current.Genre) {
				genres[genre] = true
			}
			if current.Title != "Edited Song" || current.Album != "Album" ||
				len(artists) != 3 || !artists["Artist"] || !artists["Collaborator"] || !artists["EditorGuest"] ||
				len(genres) != 2 || !genres["Jazz"] || !genres["Blues"] {
				t.Fatalf("writer lost concurrent tags: %+v", current)
			}
			embedded, err := id3.ReadCover(full)
			if err != nil || embedded == nil || !bytes.Equal(embedded.Data, jpg.Bytes()) {
				t.Fatalf("writer lost embedded cover: %v", err)
			}
			for _, path := range []string{"Artist/Album/01. Song.jpg", "Artist/Album/cover.jpg"} {
				if got, err := os.ReadFile(resolve(path)); err != nil || !bytes.Equal(got, jpg.Bytes()) {
					t.Fatalf("sidecar %s: %d bytes, %v", path, len(got), err)
				}
			}
			if got, err := os.ReadFile(lyricsPath); err != nil || string(got) != "[00:00.00]lyrics" {
				t.Fatalf("lyrics changed: %q, %v", got, err)
			}
			if !bytes.Equal(before, audio()) {
				t.Fatal("audio payload changed")
			}
			var title string
			var hasCover bool
			if err := env.DB.Conn().QueryRowContext(ctx, "SELECT title, has_embedded_cover FROM tracks WHERE file_path=?", rel).
				Scan(&title, &hasCover); err != nil || title != "Edited Song" || !hasCover {
				t.Fatalf("index differs from MP3: title=%q cover=%v err=%v", title, hasCover, err)
			}
		})
	}
}
