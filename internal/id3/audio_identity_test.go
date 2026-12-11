package id3

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAudioIdentityIgnoresID3TagRewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audio.mp3")
	if err := os.WriteFile(path, []byte("encoded-audio-payload"), 0600); err != nil { t.Fatal(err) }
	before, err := AudioIdentity(path)
	if err != nil { t.Fatal(err) }
	if err := WriteTags(path, TrackTags{Title:"First title",Artist:"Artist"}, nil); err != nil { t.Fatal(err) }
	afterFirstWrite, err := AudioIdentity(path)
	if err != nil { t.Fatal(err) }
	if before != afterFirstWrite { t.Fatalf("identity changed after first tag write: %q != %q",before,afterFirstWrite) }
	if err := WriteTags(path, TrackTags{Title:"Second title",Artist:"Artist"}, nil); err != nil { t.Fatal(err) }
	afterSecondWrite, err := AudioIdentity(path)
	if err != nil { t.Fatal(err) }
	if before != afterSecondWrite { t.Fatalf("identity changed after second tag write: %q != %q",before,afterSecondWrite) }
}

func TestAudioIdentityRejectsTruncatedID3Header(t *testing.T) {
	path := filepath.Join(t.TempDir(), "truncated.mp3")
	if err := os.WriteFile(path, []byte("ID3\x04\x00\x00"), 0600); err != nil { t.Fatal(err) }
	if _, err := AudioIdentity(path); err == nil { t.Fatal("expected truncated ID3 header to fail closed") }
}
