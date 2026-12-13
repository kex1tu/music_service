package resolver

import (
	"encoding/json"
	"reflect"
	"testing"

	"music-manager/internal/id3"
)

func TestYouTubeMusicSingleArtistCredits(t *testing.T) {
	tests := []struct {
		name       string
		entryJSON  string
		wantTitle  string
		wantArtist []string
		wantAlbum  string
	}{
		{
			name:       "explicit artist and album artist beat channel",
			entryJSON:  `{"title":"Channel - Песня (feat. B)","channel":"Channel - Topic","artist":"A","album_artist":"A"}`,
			wantTitle:  "Песня",
			wantArtist: []string{"A", "B"},
			wantAlbum:  "A",
		},
		{
			name:       "single without album artist keeps all track artists",
			entryJSON:  `{"title":"Песня (feat. B)","channel":"Channel - Topic","artist":"A"}`,
			wantTitle:  "Песня",
			wantArtist: []string{"A", "B"},
			wantAlbum:  `A\\B`,
		},
		{
			name:       "topic channel is fallback when metadata lacks artist",
			entryJSON:  `{"title":"Песня (feat. B)","channel":"A - Topic"}`,
			wantTitle:  "Песня",
			wantArtist: []string{"A", "B"},
			wantAlbum:  `A\\B`,
		},
		{
			name:       "explicit multiple artists do not duplicate featured artist",
			entryJSON:  `{"title":"Песня (feat. B)","channel":"Channel","artist":"A\\B"}`,
			wantTitle:  "Песня",
			wantArtist: []string{"A", "B"},
			wantAlbum:  `A\\B`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var entry ytDlpEntry
			if err := json.Unmarshal([]byte(tt.entryJSON), &entry); err != nil {
				t.Fatal(err)
			}
			title, artists := youtubeEntryArtists(entry, true)
			if title != tt.wantTitle || !reflect.DeepEqual(artists, tt.wantArtist) {
				t.Fatalf("title=%q artists=%v, want %q %v", title, artists, tt.wantTitle, tt.wantArtist)
			}
			albumArtist := youtubeAlbumArtist(entry, id3.FormatMultiValue(artists), true)
			if albumArtist != tt.wantAlbum {
				t.Errorf("album artist=%q, want %q", albumArtist, tt.wantAlbum)
			}
		})
	}
}

func TestYouTubeVideoKeepsTitleCredits(t *testing.T) {
	entry := ytDlpEntry{Title: "Video Artist - Песня (feat. B)", Channel: "Channel", Artist: "Unrelated Metadata"}
	title, artists := youtubeEntryArtists(entry, false)
	if title != "Песня" || !reflect.DeepEqual(artists, []string{"Video Artist", "B"}) {
		t.Fatalf("title=%q artists=%v", title, artists)
	}
}

func TestYouTubeMusicEnrichmentKeepsExplicitArtistFirst(t *testing.T) {
	entry := ytDlpEntry{Artist: "A"}
	got := keepYouTubeMusicArtists(entry, []string{"A", "B"}, []string{"A", "C"}, true)
	if !reflect.DeepEqual(got, []string{"A", "B", "C"}) {
		t.Fatalf("artists=%v, want explicit artist and feat first", got)
	}
	got = keepYouTubeMusicArtists(entry, []string{"A", "B"}, []string{"C", "A"}, true)
	if !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Fatalf("artists=%v, unexpected enrichment should be ignored", got)
	}
}
