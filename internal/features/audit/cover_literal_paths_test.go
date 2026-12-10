package audit

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func TestBackfillCoverUsesLiteralPercentAlbumAndTrackPaths(t *testing.T) {
	for _, pair := range [][2]string{
		{"Artist/Album%25", "Artist/Album%"},
		{"Artist/Album%2FExtra", "Artist/Album/Extra"},
		{"Artist/Album%2e", "Artist/Album."},
	} {
		t.Run(pair[0], func(t *testing.T) {
			env := testkit.NewEnv(t)
			ctx := t.Context()
			resolve := func(path string) string {
				t.Helper()
				full, err := env.MusicSandbox.Resolve(path, false, sandbox.LiteralPath)
				if err != nil {
					t.Fatal(err)
				}
				return full
			}
			read := func(path string) []byte {
				t.Helper()
				data, err := os.ReadFile(resolve(path))
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			// Create normal tagged files first, then move them to exact
			// literal names, without involving any URL decoding helper.
			for i, folder := range pair {
				file := env.CreateDummyMP3("Seed"+string(rune('A'+i))+"/song.mp3", "Song", "Artist", "Album")
				target := resolve(folder + "/01%25.mp3")
				if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(file, target); err != nil {
					t.Fatal(err)
				}
			}
			index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
			for _, folder := range pair {
				rel := folder + "/01%25.mp3"
				if err := index.IndexFile(resolve(rel), rel); err != nil {
					t.Fatal(err)
				}
			}
			otherBefore := read(pair[1] + "/01%25.mp3")
			cover := catalogFixtureJPEG(t, 100)
			const coverURL = "https://covers.example.invalid/literal.jpg"
			env.MockHTTP.RegisterJSON("itunes.apple.com/search", http.StatusOK, map[string]any{
				"results": []map[string]any{{"trackName": "Song", "artistName": "Artist", "collectionName": "Album", "artworkUrl100": coverURL}},
			})
			env.MockHTTP.RegisterFixture(coverURL, http.StatusOK, "image/jpeg", cover)
			svc := NewService(ServiceConfig{
				MusicSandbox: env.MusicSandbox, Repo: NewRepository(env.DB.Conn()),
				Scanner: index, TrackIndex: index, ITunes: resolver.NewITunesClient(env.Client), HTTPClient: env.Client,
			})
			defer svc.Close()
			result, err := svc.BackfillAlbumCover(ctx, pair[0], 0)
			if err != nil || result == nil || !result.Success || result.TracksUpdated != 1 || result.FolderPath != pair[0] {
				t.Fatalf("literal cover result: %+v %v", result, err)
			}
			for _, path := range []string{pair[0] + "/cover.jpg", pair[0] + "/01%25.jpg"} {
				if !bytes.Equal(read(path), cover) {
					t.Fatalf("wrong sidecar %q", path)
				}
			}
			got, err := id3.ReadCover(resolve(pair[0] + "/01%25.mp3"))
			if err != nil || got == nil || !bytes.Equal(got.Data, cover) {
				t.Fatalf("selected embedded cover: %v", err)
			}
			if !bytes.Equal(otherBefore, read(pair[1]+"/01%25.mp3")) {
				t.Fatal("decoded neighbor was mutated")
			}
			for _, path := range []string{pair[1] + "/cover.jpg", pair[1] + "/01%25.jpg"} {
				if _, err := os.Stat(resolve(path)); !os.IsNotExist(err) {
					t.Fatalf("decoded neighbor sidecar %q: %v", path, err)
				}
			}
		})
	}
}
