package organizer

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
)

func TestMoveAlbum_MultipleReleasesSeparation(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "organizer_multi_rel_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	_ = os.MkdirAll(musicDir, 0755)
	_ = os.MkdirAll(tmpDir, 0755)

	musicSb, err := sandbox.NewPathSandbox(musicDir)
	if err != nil {
		t.Fatalf("failed to create music sandbox: %v", err)
	}
	tmpSb, err := sandbox.NewPathSandbox(tmpDir)
	if err != nil {
		t.Fatalf("failed to create tmp sandbox: %v", err)
	}

	svc := NewService(musicSb, tmpSb)

	// Release 1: "The Dark Side of the Moon" by "Pink Floyd"
	job1Dir := filepath.Join(tmpDir, "job-1", "converted")
	_ = os.MkdirAll(job1Dir, 0755)
	job1Track := filepath.Join(job1Dir, "1.mp3")
	_ = os.WriteFile(job1Track, []byte("audio-content-track-1"), 0644)
	job1Cover := filepath.Join(tmpDir, "job-1", "cover.jpg")
	_ = os.WriteFile(job1Cover, []byte("cover-image-1"), 0644)

	// Release 2: "Abbey Road" by "The Beatles"
	job2Dir := filepath.Join(tmpDir, "job-2", "converted")
	_ = os.MkdirAll(job2Dir, 0755)
	job2Track := filepath.Join(job2Dir, "1.mp3")
	_ = os.WriteFile(job2Track, []byte("audio-content-track-2"), 0644)
	job2Cover := filepath.Join(tmpDir, "job-2", "cover.jpg")
	_ = os.WriteFile(job2Cover, []byte("cover-image-2"), 0644)

	tracks := []id3.TrackTags{
		{
			Path:        "tmp_downloads/job-1/converted/1.mp3",
			Title:       "Speak to Me",
			Artist:      "Pink Floyd",
			Album:       "The Dark Side of the Moon",
			AlbumArtist: "Pink Floyd",
			TrackNumber: 1,
			TrackTotal:  10,
			Year:        1973,
		},
		{
			Path:        "tmp_downloads/job-2/converted/1.mp3",
			Title:       "Come Together",
			Artist:      "The Beatles",
			Album:       "Abbey Road",
			AlbumArtist: "The Beatles",
			TrackNumber: 1,
			TrackTotal:  17,
			Year:        1969,
		},
	}

	// Move all tracks in one batch operation
	res, err := svc.MoveAlbum("tmp_downloads", "", "", tracks, "")
	if err != nil {
		t.Fatalf("MoveAlbum failed: %v", err)
	}

	if len(res.Tracks) != 2 {
		t.Fatalf("expected 2 updated tracks, got %d", len(res.Tracks))
	}

	// Verify track 1 landed in its own folder with correct tags
	dest1 := filepath.Join(musicDir, "The Dark Side of the Moon - Pink Floyd", "01. Speak to Me.mp3")
	if !fileExists(dest1) {
		t.Errorf("expected track 1 at %s", dest1)
	}
	destCover1 := filepath.Join(musicDir, "The Dark Side of the Moon - Pink Floyd", "cover.jpg")
	if !fileExists(destCover1) {
		t.Errorf("expected cover 1 at %s", destCover1)
	} else if data, _ := os.ReadFile(destCover1); string(data) != "cover-image-1" {
		t.Errorf("expected cover-image-1 content, got %s", string(data))
	}

	// Verify track 2 landed in its own folder with correct tags
	dest2 := filepath.Join(musicDir, "Abbey Road - The Beatles", "01. Come Together.mp3")
	if !fileExists(dest2) {
		t.Errorf("expected track 2 at %s", dest2)
	}
	destCover2 := filepath.Join(musicDir, "Abbey Road - The Beatles", "cover.jpg")
	if !fileExists(destCover2) {
		t.Errorf("expected cover 2 at %s", destCover2)
	} else if data, _ := os.ReadFile(destCover2); string(data) != "cover-image-2" {
		t.Errorf("expected cover-image-2 content, got %s", string(data))
	}

	// Verify individual track tags preserved
	tags1, err := id3.ReadTags(dest1, "The Dark Side of the Moon - Pink Floyd/01. Speak to Me.mp3")
	if err != nil {
		t.Fatalf("failed to read tags from dest1: %v", err)
	}
	if tags1.Album != "The Dark Side of the Moon" {
		t.Errorf("expected Album 'The Dark Side of the Moon', got '%s'", tags1.Album)
	}
	if tags1.AlbumArtist != "Pink Floyd" {
		t.Errorf("expected AlbumArtist 'Pink Floyd', got '%s'", tags1.AlbumArtist)
	}

	tags2, err := id3.ReadTags(dest2, "Abbey Road - The Beatles/01. Come Together.mp3")
	if err != nil {
		t.Fatalf("failed to read tags from dest2: %v", err)
	}
	if tags2.Album != "Abbey Road" {
		t.Errorf("expected Album 'Abbey Road', got '%s'", tags2.Album)
	}
	if tags2.AlbumArtist != "The Beatles" {
		t.Errorf("expected AlbumArtist 'The Beatles', got '%s'", tags2.AlbumArtist)
	}
}

func TestMoveAlbum_SingleTrackAlbumEqualsTitle(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "organizer_single_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	_ = os.MkdirAll(musicDir, 0755)
	_ = os.MkdirAll(tmpDir, 0755)

	musicSb, _ := sandbox.NewPathSandbox(musicDir)
	tmpSb, _ := sandbox.NewPathSandbox(tmpDir)
	svc := NewService(musicSb, tmpSb)

	jobDir := filepath.Join(tmpDir, "job-single", "converted")
	_ = os.MkdirAll(jobDir, 0755)
	jobTrack := filepath.Join(jobDir, "1.mp3")
	_ = os.WriteFile(jobTrack, []byte("audio-single-track"), 0644)

	tracks := []id3.TrackTags{
		{
			Path:        "tmp_downloads/job-single/converted/1.mp3",
			Title:       "Blinding Lights",
			Artist:      "The Weeknd",
			Album:       "", // Empty album -> should become "Blinding Lights"
			AlbumArtist: "The Weeknd",
			TrackNumber: 1,
		},
	}

	res, err := svc.MoveAlbum("tmp_downloads", "", "", tracks, "")
	if err != nil {
		t.Fatalf("MoveAlbum failed: %v", err)
	}

	expectedDir := "Blinding Lights - The Weeknd"
	if res.DestinationDir != expectedDir {
		t.Errorf("expected DestinationDir '%s', got '%s'", expectedDir, res.DestinationDir)
	}

	destTrack := filepath.Join(musicDir, "Blinding Lights - The Weeknd", "01. Blinding Lights.mp3")
	if !fileExists(destTrack) {
		t.Fatalf("expected track at %s", destTrack)
	}

	tags, err := id3.ReadTags(destTrack, "Blinding Lights - The Weeknd/01. Blinding Lights.mp3")
	if err != nil {
		t.Fatalf("failed to read tags: %v", err)
	}
	if tags.Album != "Blinding Lights" {
		t.Errorf("expected album tag to be set to track title 'Blinding Lights', got '%s'", tags.Album)
	}
}

func TestSaveBatch(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "organizer_save_batch_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	_ = os.MkdirAll(musicDir, 0755)
	_ = os.MkdirAll(tmpDir, 0755)

	musicSb, _ := sandbox.NewPathSandbox(musicDir)
	tmpSb, _ := sandbox.NewPathSandbox(tmpDir)
	svc := NewService(musicSb, tmpSb)

	jobDir := filepath.Join(tmpDir, "job-batch", "converted")
	_ = os.MkdirAll(jobDir, 0755)
	jobTrack := filepath.Join(jobDir, "1.mp3")
	_ = os.WriteFile(jobTrack, []byte("audio-batch-track"), 0644)

	year := 2024
	req := BatchSaveRequest{
		SourceDir: "tmp_downloads/job-batch",
		Album: AlbumMeta{
			Album:       "Release 2024",
			AlbumArtist: "Famous Artist",
			Year:        &year,
			Genre:       "Synthwave",
		},
		Tracks: []TrackTags{
			{
				Path:        "tmp_downloads/job-batch/converted/1.mp3",
				Title:       "Nightcall",
				TrackNumber: 1,
			},
		},
	}

	res, err := svc.SaveBatch(req)
	if err != nil {
		t.Fatalf("SaveBatch failed: %v", err)
	}

	if len(res.Tracks) != 1 {
		t.Fatalf("expected 1 track in result, got %d", len(res.Tracks))
	}

	tr := res.Tracks[0]
	if tr.Album != "Release 2024" {
		t.Errorf("expected inherited Album 'Release 2024', got %q", tr.Album)
	}
	if tr.AlbumArtist != "Famous Artist" {
		t.Errorf("expected inherited AlbumArtist 'Famous Artist', got %q", tr.AlbumArtist)
	}
	if tr.Year != 2024 {
		t.Errorf("expected inherited Year 2024, got %d", tr.Year)
	}
	if tr.Genre != "Synthwave" {
		t.Errorf("expected inherited Genre 'Synthwave', got %q", tr.Genre)
	}
}

func TestSaveBatch_SingleTrackMetadataPropagationToRelease(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "organizer_single_prop_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	_ = os.MkdirAll(musicDir, 0755)
	_ = os.MkdirAll(tmpDir, 0755)

	musicSb, _ := sandbox.NewPathSandbox(musicDir)
	tmpSb, _ := sandbox.NewPathSandbox(tmpDir)
	svc := NewService(musicSb, tmpSb)

	jobDir := filepath.Join(tmpDir, "job-single", "converted")
	_ = os.MkdirAll(jobDir, 0755)
	jobTrack := filepath.Join(jobDir, "1.mp3")
	_ = os.WriteFile(jobTrack, []byte("audio-single-track"), 0644)

	// Single track download where release-level album and artist are empty/omitted
	req := BatchSaveRequest{
		SourceDir: "tmp_downloads/job-single",
		Album: AlbumMeta{
			Album:       "", // Empty or single
			AlbumArtist: "",
			Year:        nil,
			Genre:       "",
		},
		Tracks: []TrackTags{
			{
				Path:        "tmp_downloads/job-single/converted/1.mp3",
				Title:       "Hit Song",
				Artist:      "Main Artist",
				TrackNumber: 1,
				Year:        2023,
				Genre:       "Hip-Hop",
			},
		},
	}

	res, err := svc.SaveBatch(req)
	if err != nil {
		t.Fatalf("SaveBatch failed: %v", err)
	}

	if len(res.Tracks) != 1 {
		t.Fatalf("expected 1 track in result, got %d", len(res.Tracks))
	}

	tr := res.Tracks[0]
	if tr.Album != "Hit Song" {
		t.Errorf("expected Album 'Hit Song', got %q", tr.Album)
	}
	if tr.AlbumArtist != "Main Artist" {
		t.Errorf("expected AlbumArtist 'Main Artist', got %q", tr.AlbumArtist)
	}
	if tr.Year != 2023 {
		t.Errorf("expected Year 2023, got %d", tr.Year)
	}
	if tr.Genre != "Hip-Hop" {
		t.Errorf("expected Genre 'Hip-Hop', got %q", tr.Genre)
	}

	expectedDir := "Hit Song - Main Artist"
	if res.DestinationDir != expectedDir {
		t.Errorf("expected DestinationDir %q, got %q", expectedDir, res.DestinationDir)
	}
}

func TestOrganizer_EmptyDirCleanup(t *testing.T) {
	tempDir := t.TempDir()
	musicDir := filepath.Join(tempDir, "music")
	_ = os.MkdirAll(musicDir, 0755)

	// 1. Full empty hierarchy cleanup
	nestedDir := filepath.Join(musicDir, "EmptyArtist", "EmptyAlbum", "SubDir")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatal(err)
	}

	CleanEmptyParents(nestedDir, musicDir)

	if fileExists(filepath.Join(musicDir, "EmptyArtist")) || dirExists(filepath.Join(musicDir, "EmptyArtist")) {
		t.Errorf("expected EmptyArtist to be cleaned up")
	}
	if !dirExists(musicDir) {
		t.Errorf("expected root musicDir to remain intact")
	}

	// 2. Partial cleanup when sibling has files
	artistDir := filepath.Join(musicDir, "ActiveArtist")
	album1 := filepath.Join(artistDir, "EmptyAlbum")
	album2 := filepath.Join(artistDir, "FullAlbum")
	_ = os.MkdirAll(album1, 0755)
	_ = os.MkdirAll(album2, 0755)
	_ = os.WriteFile(filepath.Join(album2, "song.mp3"), []byte("data"), 0644)

	CleanEmptyParents(album1, musicDir)

	if dirExists(album1) {
		t.Errorf("expected album1 to be removed")
	}
	if !dirExists(artistDir) {
		t.Errorf("expected active artistDir to be preserved because album2 has files")
	}
}

func TestOrganizer_RemoveIfEmpty(t *testing.T) {
	tempDir := t.TempDir()
	emptyDir := filepath.Join(tempDir, "empty")
	_ = os.MkdirAll(emptyDir, 0755)

	RemoveIfEmpty(emptyDir)
	if dirExists(emptyDir) {
		t.Errorf("expected empty dir to be removed")
	}

	fullDir := filepath.Join(tempDir, "full")
	_ = os.MkdirAll(fullDir, 0755)
	_ = os.WriteFile(filepath.Join(fullDir, "file.txt"), []byte("hi"), 0644)

	RemoveIfEmpty(fullDir)
	if !dirExists(fullDir) {
		t.Errorf("expected non-empty dir to not be removed")
	}
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func TestOrganizer_Component_LongCyrillicAndEmojiWithCompanions(t *testing.T) {
	tempDir := t.TempDir()
	musicDir := filepath.Join(tempDir, "music")
	tmpDir := filepath.Join(tempDir, "tmp")
	_ = os.MkdirAll(musicDir, 0755)
	_ = os.MkdirAll(tmpDir, 0755)

	musicSb, err := sandbox.NewPathSandbox(musicDir)
	if err != nil {
		t.Fatalf("failed to create music sandbox: %v", err)
	}
	tmpSb, err := sandbox.NewPathSandbox(tmpDir)
	if err != nil {
		t.Fatalf("failed to create tmp sandbox: %v", err)
	}

	svc := NewService(musicSb, tmpSb)

	jobDir := filepath.Join(tmpDir, "job-long", "converted")
	_ = os.MkdirAll(jobDir, 0755)

	longArtist := strings.Repeat("ОченьДлинныйИсполнительРусскогоРока", 10) // 350 runes, 700 bytes
	longAlbum := strings.Repeat("НевероятноДлинноеНазваниеАльбома", 10)     // 320 runes, 640 bytes
	longTitle1 := strings.Repeat("ДлиннейшаяПесняНаКириллице", 12)          // 300 runes, 600 bytes
	longTitle2 := strings.Repeat("🎧🔥МузыкаБудущего🎵🚀", 15)                  // 210 runes, 540 bytes

	// Staging files
	track1Path := filepath.Join(jobDir, "1.mp3")
	track1LRC := filepath.Join(jobDir, "1.lrc")
	track1JPG := filepath.Join(jobDir, "1.jpeg")
	_ = os.WriteFile(track1Path, []byte("audio-content-1"), 0644)
	_ = os.WriteFile(track1LRC, []byte("[00:01.00] lyrics for track 1"), 0644)
	_ = os.WriteFile(track1JPG, []byte("jpeg-cover-data-1"), 0644)

	track2Path := filepath.Join(jobDir, "2.mp3")
	track2LRC := filepath.Join(jobDir, "2.lrc")
	_ = os.WriteFile(track2Path, []byte("audio-content-2"), 0644)
	_ = os.WriteFile(track2LRC, []byte("[00:01.00] lyrics for track 2"), 0644)

	// Track 3 is a duplicate title / same track number with different content (collision after truncation)
	track3Path := filepath.Join(jobDir, "3.mp3")
	track3LRC := filepath.Join(jobDir, "3.lrc")
	_ = os.WriteFile(track3Path, []byte("audio-content-3-duplicate-title"), 0644)
	_ = os.WriteFile(track3LRC, []byte("[00:01.00] lyrics for track 3"), 0644)

	req := BatchSaveRequest{
		SourceDir: "tmp_downloads/job-long/converted",
		Album: AlbumMeta{
			AlbumArtist: longArtist,
			Album:       longAlbum,
		},
		Tracks: []id3.TrackTags{
			{
				Path:        "tmp_downloads/job-long/converted/1.mp3",
				Title:       longTitle1,
				Artist:      longArtist,
				Album:       longAlbum,
				AlbumArtist: longArtist,
				TrackNumber: 1,
			},
			{
				Path:        "tmp_downloads/job-long/converted/2.mp3",
				Title:       longTitle2,
				Artist:      longArtist,
				Album:       longAlbum,
				AlbumArtist: longArtist,
				TrackNumber: 2,
			},
			{
				Path:        "tmp_downloads/job-long/converted/3.mp3",
				Title:       longTitle1, // Same title and track number to force collision
				Artist:      longArtist,
				Album:       longAlbum,
				AlbumArtist: longArtist,
				TrackNumber: 1,
			},
		},
	}

	res, err := svc.SaveBatch(req)
	if err != nil {
		t.Fatalf("SaveBatch failed: %v", err)
	}

	if res == nil {
		t.Fatal("expected non-nil OrganizerResult")
	}

	// 1. Destination directory must exist and length <= 255 bytes
	destDirFullPath := filepath.Join(musicDir, res.DestinationDir)
	if !dirExists(destDirFullPath) {
		t.Fatalf("destination directory not created: %s", destDirFullPath)
	}
	if len(res.DestinationDir) > MaxComponentBytes {
		t.Errorf("DestinationDir len = %d > %d", len(res.DestinationDir), MaxComponentBytes)
	}
	if !utf8.ValidString(res.DestinationDir) {
		t.Errorf("DestinationDir is not valid UTF-8: %s", res.DestinationDir)
	}

	// 2. All files in destination directory must have valid names <= 255 bytes
	entries, err := os.ReadDir(destDirFullPath)
	if err != nil {
		t.Fatalf("failed to read destDir: %v", err)
	}

	mp3Count := 0
	lrcCount := 0
	jpegCount := 0
	for _, e := range entries {
		name := e.Name()
		if len(name) > MaxComponentBytes {
			t.Errorf("entry name %q exceeds MaxComponentBytes: %d > %d", name, len(name), MaxComponentBytes)
		}
		if !utf8.ValidString(name) {
			t.Errorf("entry name %q is not valid UTF-8", name)
		}
		if strings.HasSuffix(name, ".mp3") {
			mp3Count++
		}
		if strings.HasSuffix(name, ".lrc") {
			lrcCount++
		}
		if strings.HasSuffix(name, ".jpeg") {
			jpegCount++
		}
	}

	// We expect 3 MP3 files (track 1, track 2, and track 3 suffixed)
	if mp3Count != 3 {
		t.Errorf("expected 3 MP3 files, found %d", mp3Count)
	}
	// We expect 3 LRC files (one for each track, including suffixed for track 3)
	if lrcCount != 3 {
		t.Errorf("expected 3 LRC files, found %d", lrcCount)
	}
	// We expect 1 JPEG file (companion of track 1)
	if jpegCount < 1 {
		t.Errorf("expected at least 1 JPEG companion file, found %d", jpegCount)
	}

	// Verify all 3 tracks in res.Tracks are accounted for
	if len(res.Tracks) != 3 {
		t.Fatalf("expected 3 returned tracks, got %d", len(res.Tracks))
	}

	t.Logf("Track 0 path: %s", res.Tracks[0].Path)
	t.Logf("Track 1 path: %s", res.Tracks[1].Path)
	t.Logf("Track 2 path: %s", res.Tracks[2].Path)

	// Verify audio file contents are intact and not overwritten
	track1MovedFull := filepath.Join(musicDir, res.Tracks[0].Path)
	track3MovedFull := filepath.Join(musicDir, res.Tracks[2].Path)
	if track1MovedFull == track3MovedFull {
		t.Fatalf("track 1 and track 3 have identical paths: %s", track1MovedFull)
	}

	content1, _ := os.ReadFile(track1MovedFull)
	content3, _ := os.ReadFile(track3MovedFull)
	t.Logf("content1 len: %d, endsWith: %s", len(content1), string(content1[max(0, len(content1)-50):]))
	t.Logf("content3 len: %d, endsWith: %s", len(content3), string(content3[max(0, len(content3)-50):]))
	if !strings.Contains(string(content1), "audio-content-1") {
		t.Errorf("track 1 content mismatch: %q", string(content1))
	}
	if !strings.Contains(string(content3), "audio-content-3-duplicate-title") {
		t.Errorf("track 3 content mismatch: %q", string(content3))
	}

	// Verify companion LRC contents are intact
	lrc1Path := strings.TrimSuffix(track1MovedFull, ".mp3") + ".lrc"
	lrc3Path := strings.TrimSuffix(track3MovedFull, ".mp3") + ".lrc"
	lrcContent1, _ := os.ReadFile(lrc1Path)
	lrcContent3, _ := os.ReadFile(lrc3Path)
	if string(lrcContent1) != "[00:01.00] lyrics for track 1" {
		t.Errorf("track 1 lyrics mismatch: %q", string(lrcContent1))
	}
	if string(lrcContent3) != "[00:01.00] lyrics for track 3" {
		t.Errorf("track 3 lyrics mismatch: %q", string(lrcContent3))
	}
}

func TestMoveAlbumIntoKeepsEditionsAndDiscsSeparate(t *testing.T) {
	music, staging := t.TempDir(), t.TempDir()
	musicSandbox, err := sandbox.NewPathSandbox(music)
	if err != nil {
		t.Fatal(err)
	}
	tmpSandbox, err := sandbox.NewPathSandbox(staging)
	if err != nil {
		t.Fatal(err)
	}
	writeTrack := func(sb *sandbox.PathSandbox, rel, content string) {
		t.Helper()
		full, err := sb.Resolve(rel, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeTrack(musicSandbox, "Digital edition/Disc 1/01. Intro.mp3", "digital edition")
	writeTrack(musicSandbox, "CD edition/Disc 1/01. Intro.mp3", "first disc")
	writeTrack(tmpSandbox, "job/converted/02-01. Intro.mp3", "second disc")

	org := NewService(musicSandbox, tmpSandbox)
	result, err := org.MoveAlbumInto("CD edition", "Live", "Band", []id3.TrackTags{
		{Path: "CD edition/Disc 1/01. Intro.mp3", DiscNumber: 1, TrackNumber: 1, Title: "Intro"},
		{Path: "tmp_downloads/job/converted/02-01. Intro.mp3", DiscNumber: 2, TrackNumber: 1, Title: "Intro"},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.DestinationDir != "CD edition" || len(result.Tracks) != 2 || result.Tracks[1].Path != "CD edition/CD2/01. Intro.mp3" {
		t.Fatalf("backfill moved into the wrong edition or disc: %+v", result)
	}
	other, err := os.ReadFile(filepath.Join(music, "Digital edition", "Disc 1", "01. Intro.mp3"))
	if err != nil || string(other) != "digital edition" {
		t.Fatalf("the other edition was touched: %q, %v", other, err)
	}
}

func TestMoveAlbumIntoLiteralEditionAndTrackPaths(t *testing.T) {
	music, staging := t.TempDir(), t.TempDir()
	musicSB, err := sandbox.NewPathSandbox(music)
	if err != nil {
		t.Fatal(err)
	}
	defer musicSB.Close()
	tmpSB, err := sandbox.NewPathSandbox(staging)
	if err != nil {
		t.Fatal(err)
	}
	defer tmpSB.Close()
	write := func(sb *sandbox.PathSandbox, rel, content string, syntax ...sandbox.PathSyntax) string {
		t.Helper()
		full, err := sb.Resolve(rel, false, syntax...)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		return full
	}
	const folder = "Live%25%2F%2eEdition"
	const existing = folder + "/01. Existing%2e.mp3"
	const staged = "job/converted/New%2FTrack.mp3"
	const imported = folder + "/02. New%2FTrack.mp3"
	write(musicSB, existing, "selected edition audio", sandbox.LiteralPath)
	decoded := write(musicSB, existing, "other edition audio")
	shadow := write(tmpSB, existing, "unrelated staged audio", sandbox.LiteralPath)
	write(tmpSB, staged, "new track audio", sandbox.LiteralPath)
	stagedShadow := write(tmpSB, staged, "decoded staged audio")
	write(tmpSB, "job/converted/New%2FTrack.lrc", "literal lyrics", sandbox.LiteralPath)
	result, err := NewService(musicSB, tmpSB).MoveAlbumInto(folder, "Live", "Band", []id3.TrackTags{
		{Path: existing, TrackNumber: 1, Title: "Existing"},
		{Path: "tmp_downloads/" + staged, TrackNumber: 2, Title: "New%2FTrack"},
	}, "")
	if err != nil || result == nil || !result.Complete() || len(result.Tracks) != 2 {
		t.Fatalf("literal backfill: %+v, %v", result, err)
	}
	if result.DestinationDir != folder || result.Tracks[0].Path != existing || result.Tracks[1].Path != imported {
		t.Fatalf("incorrect literal destinations: %+v", result)
	}
	for path, want := range map[string]string{
		decoded: "other edition audio", shadow: "unrelated staged audio", stagedShadow: "decoded staged audio",
		filepath.Join(music, folder, "02. New%2FTrack.lrc"): "literal lyrics",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("unexpected change to %q: %q, %v", path, got, err)
		}
	}
	for _, rel := range []string{existing, imported} {
		full, err := musicSB.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(full); err != nil {
			t.Fatalf("missing literal destination %s: %v", rel, err)
		}
	}
}

func TestMoveAlbumNoMergePreservesPublishedTrackAndArtwork(t *testing.T) {
	root := t.TempDir()
	musicDir := filepath.Join(root, "music")
	tmpDir := filepath.Join(root, "tmp")
	if err := os.MkdirAll(musicDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		t.Fatal(err)
	}
	musicSandbox, err := sandbox.NewPathSandbox(musicDir)
	if err != nil {
		t.Fatal(err)
	}
	tmpSandbox, err := sandbox.NewPathSandbox(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	albumDir := filepath.Join(musicDir, "Album - Artist")
	if err := os.MkdirAll(albumDir, 0755); err != nil {
		t.Fatal(err)
	}
	existingTrack := filepath.Join(albumDir, "01. Song.mp3")
	existingTags := id3.TrackTags{
		Path: "Album - Artist/01. Song.mp3", Title: "Original",
		Artist: "Artist", Album: "Album", AlbumArtist: "Artist", TrackNumber: 1,
	}
	if err := os.WriteFile(existingTrack, []byte("audio-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := id3.WriteTags(existingTrack, existingTags, nil); err != nil {
		t.Fatal(err)
	}
	publishedBytes, err := os.ReadFile(existingTrack)
	if err != nil {
		t.Fatal(err)
	}

	existingCover := filepath.Join(albumDir, "cover.jpg")
	if err := os.WriteFile(existingCover, []byte("published-cover"), 0644); err != nil {
		t.Fatal(err)
	}
	existingSidecar := filepath.Join(albumDir, "01. Song.jpg")
	if err := os.WriteFile(existingSidecar, []byte("published-sidecar"), 0644); err != nil {
		t.Fatal(err)
	}

	stagingDir := filepath.Join(tmpDir, "job-user", "converted")
	if err := os.MkdirAll(stagingDir, 0755); err != nil {
		t.Fatal(err)
	}
	stagedTrack := filepath.Join(stagingDir, "1.mp3")
	if err := os.WriteFile(stagedTrack, publishedBytes, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "1.jpg"), []byte("staged-sidecar"), 0644); err != nil {
		t.Fatal(err)
	}

	service := NewService(musicSandbox, tmpSandbox)
	result, err := service.MoveAlbumNoMergeContext(
		context.Background(),
		"tmp_downloads/job-user/converted",
		"Album",
		"Artist",
		[]id3.TrackTags{{
			Path: "tmp_downloads/job-user/converted/1.mp3",
			Title: "Song", Artist: "Artist", Album: "Album", AlbumArtist: "Artist",
			TrackNumber: 1,
		}},
		base64.StdEncoding.EncodeToString([]byte("new-cover")),
	)
	if err != nil {
		t.Fatalf("MoveAlbumNoMergeContext failed: %v", err)
	}
	if len(result.TrackResults) != 1 || result.TrackResults[0].Status != "moved" {
		t.Fatalf("expected one moved track, got %+v", result.TrackResults)
	}
	if result.TrackResults[0].DestinationPath == "Album - Artist/01. Song.mp3" {
		t.Fatalf("user import merged into the existing published track: %+v", result.TrackResults[0])
	}
	newTrack := filepath.Join(musicDir, filepath.FromSlash(result.TrackResults[0].DestinationPath))
	if _, err := os.Stat(newTrack); err != nil {
		t.Fatalf("expected a separate imported track at %s: %v", newTrack, err)
	}

	afterBytes, err := os.ReadFile(existingTrack)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterBytes) != string(publishedBytes) {
		t.Fatal("existing published audio file was modified")
	}
	afterTags, err := id3.ReadTags(existingTrack, "Album - Artist/01. Song.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if afterTags.Title != "Original" {
		t.Fatalf("published ID3 title changed: got %q", afterTags.Title)
	}
	coverBytes, err := os.ReadFile(existingCover)
	if err != nil {
		t.Fatal(err)
	}
	if string(coverBytes) != "published-cover" {
		t.Fatal("existing album cover was overwritten")
	}
	sidecarBytes, err := os.ReadFile(existingSidecar)
	if err != nil {
		t.Fatal(err)
	}
	if string(sidecarBytes) != "published-sidecar" {
		t.Fatal("existing track sidecar was overwritten")
	}
	newSidecar := strings.TrimSuffix(newTrack, filepath.Ext(newTrack)) + ".jpg"
	newSidecarBytes, err := os.ReadFile(newSidecar)
	if err != nil {
		t.Fatalf("expected staged sidecar to move alongside the new track: %v", err)
	}
	if string(newSidecarBytes) != "staged-sidecar" {
		t.Fatalf("unexpected staged sidecar content: %q", newSidecarBytes)
	}
}
