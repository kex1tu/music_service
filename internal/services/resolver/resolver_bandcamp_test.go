package resolver

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"music-manager/internal/id3"
)

func TestBandcampTrackMetadata(t *testing.T) {
	tests := []struct {
		name, input, title string
		artists            []string
	}{
		{"native track", `{"artist":"Artist","uploader":"Label","track":"Song - Remix","title":"Wrong - Song - Remix"}`, "Song - Remix", []string{"Artist"}},
		{"album fallback", `{"album_artist":"Album Artist","uploader":"Label","track":"Song"}`, "Song", []string{"Album Artist"}},
		{"uploader fallback", `{"uploader":"Label Music","title":"Label Music - Song - Remix"}`, "Song - Remix", []string{"Label Music"}},
		{"structured credits", `{"artists":["Artist","Guest"],"artist":"Wrong","album_artists":["Label"],"track":"Song (feat. Guest)"}`, "Song", []string{"Artist", "Guest"}},
		{"featured credits", `{"artist":"Artist feat. Guest","track":"Song (feat. Guest)"}`, "Song", []string{"Artist", "Guest"}},
		{"preserve group name", `{"artist":"Earth, Wind & Fire","track":"Song"}`, "Song", []string{"Earth, Wind & Fire"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var entry bandcampEntry
			if err := json.Unmarshal([]byte(tt.input), &entry); err != nil {
				t.Fatal(err)
			}
			title, artist := bandcampTrackMetadata(entry)
			if title != tt.title || !reflect.DeepEqual(id3.ParseMultiValue(artist), tt.artists) {
				t.Fatalf("got title=%q artist=%q; want %q %v", title, artist, tt.title, tt.artists)
			}
		})
	}
}

func TestResolveBandcampAlbumMetadata(t *testing.T) {
	const albumURL = "https://label.bandcamp.com/album/compilation"
	const firstURL = "https://label.bandcamp.com/track/first"
	const secondURL = "https://label.bandcamp.com/track/second"
	var calls []string
	meta, tracks, err := resolveBandcampMetadata(context.Background(), albumURL, func(_ context.Context, rawURL string, single bool) ([]bandcampEntry, error) {
		calls = append(calls, rawURL)
		switch rawURL {
		case albumURL:
			if single {
				t.Fatal("album must be extracted as a playlist")
			}
			return []bandcampEntry{
				{ytDlpEntry: ytDlpEntry{ID: "1", Title: "Wrong title", Track: "First", Artist: "One", Album: "Compilation", AlbumArtist: "Various Artists", WebpageURL: firstURL, Duration: 120.5, TrackNumber: float64(1)}},
				{ytDlpEntry: ytDlpEntry{ID: "2", Track: "Second", Artist: "Two", Album: "Compilation", WebpageURL: secondURL, TrackNumber: "2"}},
			}, nil
		case secondURL:
			if !single {
				t.Fatal("duration retry must request a single track")
			}
			return []bandcampEntry{{ytDlpEntry: ytDlpEntry{ID: "2", Artist: "Wrong artist", Duration: 185.7}}}, nil
		default:
			t.Fatalf("unexpected fetch: %s", rawURL)
			return nil, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if meta.AlbumTitle != "Compilation" || meta.AlbumArtist != "Various Artists" || meta.TotalTracks != 2 || len(tracks) != 2 {
		t.Fatalf("unexpected release: %+v, tracks=%+v", meta, tracks)
	}
	for i, want := range []struct {
		title, artist, source string
		duration              int
	}{{"First", "One", firstURL, 120}, {"Second", "Two", secondURL, 185}} {
		got := tracks[i]
		if got.Title != want.title || got.Artist != want.artist || got.AudioSourceURL != want.source || got.Duration != want.duration ||
			got.AlbumArtist != "Various Artists" || got.TrackNumber != i+1 || got.TrackTotal == nil || *got.TrackTotal != 2 {
			t.Fatalf("track %d: %+v", i, got)
		}
	}
	if !reflect.DeepEqual(calls, []string{albumURL, secondURL}) {
		t.Fatalf("unexpected calls: %v", calls)
	}
}

func TestResolveBandcampSingleMissingDuration(t *testing.T) {
	const trackURL = "https://artist.bandcamp.com/track/song"
	for _, tc := range []struct {
		name     string
		details  []bandcampEntry
		err      error
		duration int
	}{
		{"recovered", []bandcampEntry{{ytDlpEntry: ytDlpEntry{ID: "1", Duration: 92.4}}}, nil, 92},
		{"still missing", []bandcampEntry{{ytDlpEntry: ytDlpEntry{ID: "1"}}}, nil, 0},
		{"failed", nil, errors.New("unavailable"), 0},
		{"wrong track", []bandcampEntry{{ytDlpEntry: ytDlpEntry{ID: "2", Duration: 92}}}, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			meta, tracks, err := resolveBandcampMetadata(context.Background(), trackURL, func(_ context.Context, rawURL string, single bool) ([]bandcampEntry, error) {
				if rawURL != trackURL || !single {
					t.Fatalf("unexpected request: %s, single=%v", rawURL, single)
				}
				calls++
				if calls == 1 {
					return []bandcampEntry{{ytDlpEntry: ytDlpEntry{ID: "1", Track: "Song", Artist: "Artist"}}}, nil
				}
				return tc.details, tc.err
			})
			if err != nil || len(tracks) != 1 || calls != 2 {
				t.Fatalf("err=%v tracks=%+v calls=%d", err, tracks, calls)
			}
			if meta.AlbumTitle != "Song" || tracks[0].Duration != tc.duration || tracks[0].Artist != "Artist" || tracks[0].AudioSourceURL != trackURL {
				t.Fatalf("unexpected metadata: %+v %+v", meta, tracks)
			}
		})
	}
}

func TestBandcampRejectsForeignTrackURL(t *testing.T) {
	const albumURL = "https://label.bandcamp.com/album/compilation"
	_, _, err := resolveBandcampMetadata(context.Background(), albumURL, func(_ context.Context, _ string, _ bool) ([]bandcampEntry, error) {
		return []bandcampEntry{{ytDlpEntry: ytDlpEntry{ID: "1", URL: "https://bandcamp.com.example.org/track/song"}}}, nil
	})
	if err == nil {
		t.Fatal("expected invalid track URL to be rejected")
	}
}
