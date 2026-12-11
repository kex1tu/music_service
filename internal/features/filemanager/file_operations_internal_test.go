package filemanager

import (
	"errors"
	"testing"
)

func TestRemoveLibraryTrackWithSidecarsKeepsMP3WhenCompanionRemovalFails(t *testing.T) {
	failure := errors.New("injected sidecar removal failure")
	var removed []string
	err := removeLibraryTrackWithSidecars("Album/01.mp3", []string{"Album/01.lrc", "Album/01.jpg"}, func(path string) error {
		if path == "Album/01.jpg" {
			return failure
		}
		removed = append(removed, path)
		return nil
	})
	if !errors.Is(err, failure) {
		t.Fatalf("expected injected failure, got %v", err)
	}
	if len(removed) != 1 || removed[0] != "Album/01.lrc" {
		t.Fatalf("unexpected removal order: %v", removed)
	}
	for _, path := range removed {
		if path == "Album/01.mp3" {
			t.Fatal("primary MP3 was removed after companion cleanup failed")
		}
	}
}
