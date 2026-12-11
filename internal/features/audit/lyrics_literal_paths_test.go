package audit

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/services/lyrics"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

// The batch lyrics worker receives an already decoded path from the index.
// A direct HTTP lyrics contract alone does not exercise this writer.
func TestBatchLyricsUsesLiteralIndexedPath(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := t.Context()
	const selected = "Album/100%25.mp3"
	const neighbor = "Album/100%.mp3"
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
	for i, path := range []string{selected, neighbor} {
		from := env.CreateDummyMP3("Seed"+string(rune('A'+i))+"/song.mp3", "Song", "Artist", "Album")
		target := resolve(path)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(from, target); err != nil {
			t.Fatal(err)
		}
	}
	const neighborLRC = "Album/100%.lrc"
	if err := os.WriteFile(resolve(neighborLRC), []byte("[00:01.00]neighbor"), 0644); err != nil {
		t.Fatal(err)
	}
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	for _, path := range []string{selected, neighbor} {
		if err := index.IndexFile(resolve(path), path); err != nil {
			t.Fatal(err)
		}
	}
	selectedBefore, neighborBefore := read(selected), read(neighbor)
	const text = "[00:01.00]selected"
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox, Repo: NewRepository(env.DB.Conn()),
		Scanner: index, TrackIndex: index, Lyrics: lyrics.NewService(env.MusicSandbox),
	})
	defer svc.Close()
	if err := svc.saveBatchTrackLyrics(ctx, selected, &lyrics.LyricsSearchResult{Lyrics: text, Synced: true}); err != nil {
		t.Fatal(err)
	}
	if got := string(read("Album/100%25.lrc")); got != text {
		t.Fatalf("selected lyrics: %q", got)
	}
	if got := string(read(neighborLRC)); got != "[00:01.00]neighbor" {
		t.Fatalf("decoded neighbor lyrics changed: %q", got)
	}
	if !bytes.Equal(selectedBefore, read(selected)) || !bytes.Equal(neighborBefore, read(neighbor)) {
		t.Fatal("batch lyrics modified audio")
	}
}
