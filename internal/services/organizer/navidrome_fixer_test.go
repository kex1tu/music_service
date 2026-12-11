package organizer

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
	"music-manager/internal/testkit"
)

func TestNormalizeNavidromeLibrary_RewritesOnlyLegacySeparators(t *testing.T) {
	root := t.TempDir()
	sb, err := sandbox.NewPathSandbox(root)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(sb, sb)
	tags := id3.TrackTags{
		Title:       "Song",
		Album:       "Album",
		Artist:      id3.FormatMultiValue([]string{"Lead", "Guest"}),
		AlbumArtist: id3.FormatMultiValue([]string{"First", "Second"}),
		Genre:       id3.FormatMultiValue([]string{"Rock", "Pop"}),
		TrackNumber: 1,
		TrackTotal:  1,
		DiscNumber:  1,
		DiscTotal:   1,
	}
	canonical, err := testkit.CreateDummyMP3WithTags(sb, "canonical.mp3", tags, nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := testkit.CreateDummyMP3WithTags(sb, "legacy.mp3", tags, nil)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(canonical)
	if err != nil {
		t.Fatal(err)
	}
	legacyAudio := original
	for _, field := range [][2]string{{"Lead", "Guest"}, {"First", "Second"}, {"Rock", "Pop"}} {
		canonicalValue := []byte(field[0] + "\x00" + field[1])
		if !bytes.Contains(legacyAudio, canonicalValue) {
			t.Fatalf("fixture missing %q", canonicalValue)
		}
		legacyAudio = bytes.ReplaceAll(legacyAudio, canonicalValue, []byte(field[0]+"\\"+field[1]))
	}
	if err := os.WriteFile(legacy, legacyAudio, 0644); err != nil {
		t.Fatal(err)
	}

	var rewritten []string
	report, err := service.NormalizeNavidromeLibrary(t.Context(), func(path string) {
		rewritten = append(rewritten, path)
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.TagsNormalized != 1 || len(rewritten) != 1 || rewritten[0] != "legacy.mp3" {
		t.Fatalf("expected only the legacy track to be rewritten, got %+v and %v", report, rewritten)
	}
	for _, path := range []string{canonical, legacy} {
		actual, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual, original) {
			t.Fatalf("%s: expected canonical frames and unchanged audio", filepath.Base(path))
		}
	}
	report, err = service.NormalizeNavidromeLibrary(t.Context(), nil)
	if err != nil || report.TagsNormalized != 0 {
		t.Fatalf("repeat normalization rewrote tags: %+v, %v", report, err)
	}
}

func TestNormalizeNavidromeLibraryPreservesLiteralPercentPath(t *testing.T) {
	root := t.TempDir()
	sb, err := sandbox.NewPathSandbox(root)
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	seed, err := testkit.CreateDummyMP3WithTags(sb, "seed.mp3", id3.TrackTags{
		Title: "Song", Artist: id3.FormatMultiValue([]string{"Lead", "Guest"}), Album: "Album", TrackNumber: 1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := os.ReadFile(seed)
	if err != nil {
		t.Fatal(err)
	}
	legacy := bytes.ReplaceAll(canonical, []byte("Lead\x00Guest"), []byte("Lead\\Guest"))
	if bytes.Equal(legacy, canonical) {
		t.Fatal("fixture did not contain a canonical multi-value frame")
	}
	if err := os.WriteFile(seed, legacy, 0644); err != nil {
		t.Fatal(err)
	}
	rel := "Artist %25/Album %2f/01.mp3"
	dir, err := sb.Resolve("Artist %25/Album %2f", true, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	target, err := sb.Resolve(rel, false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(seed, target); err != nil {
		t.Fatal(err)
	}
	var normalized []string
	report, err := NewService(sb, sb).NormalizeNavidromeLibrary(t.Context(), func(path string) {
		normalized = append(normalized, path)
	})
	if err != nil || report.TagsNormalized != 1 || len(normalized) != 1 || normalized[0] != rel {
		t.Fatalf("literal path was not normalized: report=%+v paths=%v err=%v", report, normalized, err)
	}
	got, err := id3.ReadTags(target, rel)
	if err != nil || got.Artist != id3.FormatMultiValue([]string{"Lead", "Guest"}) {
		t.Fatalf("literal file tags changed incorrectly: %+v %v", got, err)
	}
	actual, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(actual, []byte("Lead\x00Guest")) || bytes.Contains(actual, []byte("Lead\\Guest")) {
		t.Fatal("literal file did not regain canonical multi-value frame")
	}
}

func TestFixLibraryPermissions(t *testing.T) {
	tempDir := t.TempDir()

	subDir := filepath.Join(tempDir, "Album - Artist")
	if err := os.MkdirAll(subDir, 0700); err != nil {
		t.Fatalf("failed to create subdir: %v", err)
	}

	testFile := filepath.Join(subDir, "01. Song.mp3")
	if err := os.WriteFile(testFile, []byte("fake mp3 data"), 0600); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	dirsFixed, filesFixed, err := FixLibraryPermissions(tempDir)
	if err != nil {
		t.Fatalf("FixLibraryPermissions returned error: %v", err)
	}

	if dirsFixed == 0 && filesFixed == 0 {
		t.Errorf("expected fixes, got dirsFixed=%d, filesFixed=%d", dirsFixed, filesFixed)
	}

	dirInfo, err := os.Stat(subDir)
	if err != nil || dirInfo.Mode().Perm() != 0755 {
		t.Errorf("expected dir perm 0755, got %v", dirInfo.Mode().Perm())
	}

	fileInfo, err := os.Stat(testFile)
	if err != nil || fileInfo.Mode().Perm() != 0644 {
		t.Errorf("expected file perm 0644, got %v", fileInfo.Mode().Perm())
	}
}

func TestNormalizeNavidromeLibrary(t *testing.T) {
	tempDir := t.TempDir()
	sb, err := sandbox.NewPathSandbox(tempDir)
	if err != nil {
		t.Fatalf("failed to create sandbox: %v", err)
	}

	service := NewService(sb, sb)

	albumDir := filepath.Join(tempDir, "Test Album")
	_ = os.MkdirAll(albumDir, 0755)

	trackPath := filepath.Join(albumDir, "01. Track.mp3")
	dummyAudio := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), make([]byte, 500)...)
	_ = os.WriteFile(trackPath, dummyAudio, 0600)

	// Write tag with literal backslash in artist
	tags := id3.TrackTags{
		Title:       "Track",
		Artist:      "Artist 1\\\\Artist 2",
		Album:       "Test Album",
		TrackNumber: 1,
	}
	_ = id3.WriteTags(trackPath, tags, nil)

	normalizedCount := 0
	report, err := service.NormalizeNavidromeLibrary(context.Background(), func(rel string) {
		normalizedCount++
	})
	if err != nil {
		t.Fatalf("NormalizeNavidromeLibrary error: %v", err)
	}

	if report.TotalScanned == 0 {
		t.Errorf("expected files scanned > 0")
	}

	// Verify file permissions 0644
	st, _ := os.Stat(trackPath)
	if st.Mode().Perm() != 0644 {
		t.Errorf("expected perm 0644, got %v", st.Mode().Perm())
	}
}

func TestNormalizeNavidromeLibrary_SingleTrackPromotion(t *testing.T) {
	tempDir := t.TempDir()
	sb, err := sandbox.NewPathSandbox(tempDir)
	if err != nil {
		t.Fatalf("failed to create sandbox: %v", err)
	}

	service := NewService(sb, sb)

	singleDir := filepath.Join(tempDir, "Single - Track")
	_ = os.MkdirAll(singleDir, 0755)

	trackPath := filepath.Join(singleDir, "01. Song.mp3")
	dummyAudio := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), make([]byte, 500)...)
	_ = os.WriteFile(trackPath, dummyAudio, 0644)

	// Single track downloaded previously with Album="Single", feat in title, and empty AlbumArtist
	initialTags := id3.TrackTags{
		Title:       "Great Song (feat. Collaborator)",
		Artist:      "Main Artist",
		Album:       "Single",
		AlbumArtist: "",
		TrackNumber: 1,
	}
	if err := id3.WriteTags(trackPath, initialTags, nil); err != nil {
		t.Fatalf("failed to write initial tags: %v", err)
	}

	normalizedCount := 0
	report, err := service.NormalizeNavidromeLibrary(context.Background(), func(rel string) {
		normalizedCount++
	})
	if err != nil {
		t.Fatalf("NormalizeNavidromeLibrary error: %v", err)
	}

	if report.SinglesFixed != 1 {
		t.Errorf("expected SinglesFixed=1, got %d", report.SinglesFixed)
	}
	if report.TagsNormalized != 1 {
		t.Errorf("expected TagsNormalized=1, got %d", report.TagsNormalized)
	}
	if normalizedCount != 1 {
		t.Errorf("expected callback called 1 time, got %d", normalizedCount)
	}

	rel, _ := sb.ToRelative(trackPath)
	updatedTags, err := id3.ReadTags(trackPath, rel)
	if err != nil {
		t.Fatalf("failed to read updated tags: %v", err)
	}

	if updatedTags.Title != "Great Song" {
		t.Errorf("expected Title 'Great Song', got '%s'", updatedTags.Title)
	}
	if updatedTags.Album != "Great Song" {
		t.Errorf("expected Album 'Great Song', got '%s'", updatedTags.Album)
	}
	if !strings.Contains(updatedTags.Artist, "Collaborator") {
		t.Errorf("expected Artist to contain Collaborator, got '%s'", updatedTags.Artist)
	}
	if !strings.Contains(updatedTags.AlbumArtist, "Collaborator") || !strings.Contains(updatedTags.AlbumArtist, "Main Artist") {
		t.Errorf("expected AlbumArtist to have all artists, got '%s'", updatedTags.AlbumArtist)
	}
}

func TestNormalizeNavidromeLibrary_MultiTrackUntouched(t *testing.T) {
	tempDir := t.TempDir()
	sb, err := sandbox.NewPathSandbox(tempDir)
	if err != nil {
		t.Fatalf("failed to create sandbox: %v", err)
	}

	service := NewService(sb, sb)

	albumDir := filepath.Join(tempDir, "Album - Artist")
	_ = os.MkdirAll(albumDir, 0755)

	trackPath := filepath.Join(albumDir, "01. Song.mp3")
	dummyAudio := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), make([]byte, 500)...)
	_ = os.WriteFile(trackPath, dummyAudio, 0644)

	// Multi-track album track
	initialTags := id3.TrackTags{
		Title:       "Song 1",
		Artist:      "Rock Band",
		Album:       "Masterpiece Album",
		AlbumArtist: "Rock Band",
		TrackNumber: 1,
	}
	if err := id3.WriteTags(trackPath, initialTags, nil); err != nil {
		t.Fatalf("failed to write initial tags: %v", err)
	}

	report, err := service.NormalizeNavidromeLibrary(context.Background(), nil)
	if err != nil {
		t.Fatalf("NormalizeNavidromeLibrary error: %v", err)
	}

	if report.SinglesFixed != 0 {
		t.Errorf("expected SinglesFixed=0, got %d", report.SinglesFixed)
	}
	if report.TagsNormalized != 0 {
		t.Errorf("expected TagsNormalized=0, got %d", report.TagsNormalized)
	}

	rel, _ := sb.ToRelative(trackPath)
	tags, err := id3.ReadTags(trackPath, rel)
	if err != nil {
		t.Fatalf("failed to read tags: %v", err)
	}

	if tags.Album != "Masterpiece Album" {
		t.Errorf("expected Album 'Masterpiece Album', got '%s'", tags.Album)
	}
	if tags.AlbumArtist != "Rock Band" {
		t.Errorf("expected AlbumArtist 'Rock Band', got '%s'", tags.AlbumArtist)
	}
}
