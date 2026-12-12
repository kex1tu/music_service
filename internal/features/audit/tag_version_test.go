package audit

import (
	"testing"

	"music-manager/internal/id3"
)

func TestTagVersionIgnoresDurationAndBitrateProbe(t *testing.T) {
	metadata := &id3.TrackTags{
		Path: "Artist/Album/01 - Track.mp3", Title: "Track", Artist: "Artist",
		Album: "Album", TrackNumber: 1, Year: 2024,
	}
	probed := *metadata
	probed.Duration = 245
	probed.Bitrate = 320
	if tagVersion(metadata) != tagVersion(&probed) {
		t.Fatal("audio probe properties must not invalidate an editable ID3 metadata version")
	}
	probed.Title = "Changed"
	if tagVersion(metadata) == tagVersion(&probed) {
		t.Fatal("editing an ID3 field must invalidate the metadata version")
	}
}
