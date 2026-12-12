package organizer

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
)

// React's staging editor imports each selected release in a separate request,
// even when two releases share one physical converted directory.
func TestSaveBatchSelectedStagingReleaseKeepsOtherTracksAndCovers(t *testing.T) {
	root := t.TempDir()
	musicDir := filepath.Join(root, "music")
	tmpDir := filepath.Join(root, "tmp")
	for _, dir := range []string{musicDir, filepath.Join(tmpDir, "job-a", "converted"), filepath.Join(tmpDir, "job-b", "converted")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	musicSB, err := sandbox.NewPathSandbox(musicDir)
	if err != nil {
		t.Fatal(err)
	}
	tmpSB, err := sandbox.NewPathSandbox(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(musicSB, tmpSB)
	for _, name := range []string{"job-a/converted/1.mp3", "job-a/converted/2.mp3", "job-b/converted/1.mp3"} {
		if err := os.WriteFile(filepath.Join(tmpDir, filepath.FromSlash(name)), []byte("audio-"+name), 0644); err != nil {
			t.Fatal(err)
		}
	}

	importRelease := func(name, title, source, cover string) {
		t.Helper()
		res, err := svc.SaveBatch(BatchSaveRequest{
			SourceDir: "tmp_downloads/job-a/converted",
			Tracks: []TrackTags{{
				Path: source, Title: title, Artist: "Artist", AlbumArtist: "Artist",
				Album: name, TrackNumber: 1, DiscNumber: 1,
			}},
			CoverBase64: base64.StdEncoding.EncodeToString([]byte(cover)),
		})
		if err != nil || res == nil || !res.Complete() || len(res.TrackResults) != 1 || res.TrackResults[0].SourcePath != source {
			t.Fatalf("selected release import: result=%+v err=%v", res, err)
		}
		dest := filepath.Join(musicDir, name+" - Artist", "01. "+title+".mp3")
		tags, err := id3.ReadTags(dest, "")
		if err != nil || tags.Album != name || tags.Title != title {
			t.Fatalf("incorrect destination tags: %+v err=%v", tags, err)
		}
		data, err := os.ReadFile(filepath.Join(musicDir, name+" - Artist", "cover.jpg"))
		if err != nil || string(data) != cover {
			t.Fatalf("incorrect release cover: %q err=%v", data, err)
		}
	}

	importRelease("Alpha", "First", "tmp_downloads/job-a/converted/1.mp3", "cover-alpha")
	for _, name := range []string{"job-a/converted/2.mp3", "job-b/converted/1.mp3"} {
		data, err := os.ReadFile(filepath.Join(tmpDir, filepath.FromSlash(name)))
		if err != nil || string(data) != "audio-"+name {
			t.Fatalf("unselected track changed: %s %q err=%v", name, data, err)
		}
	}
	importRelease("Beta", "Second", "tmp_downloads/job-a/converted/2.mp3", "cover-beta")
	data, err := os.ReadFile(filepath.Join(musicDir, "Alpha - Artist", "cover.jpg"))
	if err != nil || string(data) != "cover-alpha" {
		t.Fatalf("first release cover was overwritten: %q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "job-b", "converted", "1.mp3")); err != nil {
		t.Fatalf("neighbor job was touched: %v", err)
	}
}
