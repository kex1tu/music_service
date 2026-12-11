package filemanager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func TestDeleteDirectoryPreservesSiblingsAndUpdatesIndex(t *testing.T) {
	env := testkit.NewEnv(t)
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	svc := NewService(ServiceConfig{MusicSandbox: env.MusicSandbox, TmpSandbox: env.TmpSandbox, Repo: NewRepository(env.DB.Conn()), LibraryIndex: index})
	env.CreateDummyMP3("Artist/Remove/01.mp3", "Remove", "Artist", "Album")
	env.CreateDummyMP3("Artist/Keep/01.mp3", "Keep", "Artist", "Album")
	if _, err := index.ScanAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteFile(t.Context(), "Artist/Remove"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("MP3 endpoint accepted a directory: %v", err)
	}
	result, err := svc.DeleteDirectory(t.Context(), "Artist/Remove")
	if err != nil || result.DeletedTracks != 1 {
		t.Fatalf("delete directory: %+v, %v", result, err)
	}
	if _, err := safefs.Lstat(filepath.Join(env.MusicSandbox.Root(), "Artist/Remove")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed directory still exists: %v", err)
	}
	if _, err := safefs.Lstat(filepath.Join(env.MusicSandbox.Root(), "Artist/Keep/01.mp3")); err != nil {
		t.Fatalf("sibling was damaged: %v", err)
	}
	var count int
	if err := env.DB.Conn().QueryRow("SELECT count(*) FROM tracks WHERE file_path LIKE 'Artist/Remove/%'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale index: %d, %v", count, err)
	}
}

func TestDeleteDirectoryRejectsUnsafeTargets(t *testing.T) {
	env := testkit.NewEnv(t)
	svc := NewService(ServiceConfig{MusicSandbox: env.MusicSandbox, TmpSandbox: env.TmpSandbox})
	root := env.MusicSandbox.Root()
	for _, rel := range []string{"Artist/Staging", "Artist/TEMP"} {
		full, err := env.MusicSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := safefs.MkdirAll(full, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"", ".", "Artist/..", "../outside", "/absolute", "tmp", "tmp_downloads/job", "Artist/Staging", "Artist/TEMP", "Artist/.duplicate-merge-stage", "Artist/.private", "Artist\\Child", "Artist/../Keep"} {
		if _, err := svc.DeleteDirectory(t.Context(), path); err == nil {
			t.Errorf("accepted unsafe directory %q", path)
		}
	}
	for _, rel := range []string{"Artist/Staging", "Artist/TEMP"} {
		if _, err := svc.DeleteDirectory(t.Context(), rel); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("staging directory %q: got %v", rel, err)
		}
	}
	outside := t.TempDir()
	link, err := env.MusicSandbox.Resolve("link", false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteDirectory(t.Context(), "link"); err == nil {
		t.Fatal("accepted symlink escape")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside target changed: %v", err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("music root changed: %v", err)
	}
	album, err := env.MusicSandbox.Resolve("Album", false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(album, ".duplicate-merge-recovery"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteDirectory(t.Context(), "Album"); err == nil {
		t.Fatal("accepted directory containing recovery state")
	}
	if _, err := os.Stat(album); err != nil {
		t.Fatalf("recovery parent was removed: %v", err)
	}
}

type swapDirectoryIndex struct{ swap func() error }

func (s swapDirectoryIndex) DeletePath(_ context.Context, _ string, _ bool, remove func() error) (int64, error) {
	if err := s.swap(); err != nil {
		return 0, err
	}
	return 0, remove()
}

func TestDeleteDirectoryRejectsObjectSwapBeforeRemoval(t *testing.T) {
	env := testkit.NewEnv(t)
	root := env.MusicSandbox.Root()
	target := filepath.Join(root, "Album")
	if err := safefs.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(filepath.Join(target, "track.mp3"), []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	marker := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(marker, []byte("safe"), 0644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(ServiceConfig{MusicSandbox: env.MusicSandbox, LibraryIndex: swapDirectoryIndex{swap: func() error {
		if err := safefs.Rename(target, filepath.Join(root, "Moved")); err != nil {
			return err
		}
		return os.Symlink(outside, target)
	}}})
	if _, err := svc.DeleteDirectory(t.Context(), "Album"); err == nil {
		t.Fatal("swapped directory was deleted")
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "safe" {
		t.Fatalf("outside content changed: %q, %v", data, err)
	}
	if data, err := safefs.ReadFile(filepath.Join(root, "Moved/track.mp3")); err != nil || string(data) != "original" {
		t.Fatalf("original directory changed: %q, %v", data, err)
	}
}
