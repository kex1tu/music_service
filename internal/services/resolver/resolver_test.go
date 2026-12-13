package resolver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"music-manager/internal/id3"
)

func TestDetectSource_TorrentAndMagnet(t *testing.T) {
	r := NewSourceResolver(nil, nil, "")

	tests := []struct {
		input string
		want  string
	}{
		{"magnet:?xt=urn:btih:12345&dn=Radiohead+-+OK+Computer", "torrent"},
		{"https://example.com/releases/album.torrent", "torrent"},
		{"https://example.com/releases/album.torrent?passkey=xyz", "torrent"},
		{"https://www.deezer.com/album/123", "deezer"},
		{"https://www.youtube.com/watch?v=xyz", "youtube"},
	}

	for _, tt := range tests {
		got, err := r.DetectSource(tt.input)
		if err != nil {
			t.Errorf("DetectSource(%q) error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("DetectSource(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestCleanReleaseTitle(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Radiohead - OK Computer [FLAC]", "Radiohead - OK Computer"},
		{"Daft Punk - Discovery (2001) [MP3 320]", "Daft Punk - Discovery (2001)"},
		{"Pink_Floyd_-_The_Wall_(Vinyl_Rip)", "Pink Floyd - The Wall"},
		{"Linkin+Park+-+Meteora+[24bit]", "Linkin Park - Meteora"},
	}

	for _, tt := range tests {
		got := cleanReleaseTitle(tt.input)
		if got != tt.want {
			t.Errorf("cleanReleaseTitle(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestResolve_TorrentNotFound(t *testing.T) {
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"data":[]}`))}, nil
	})
	r := NewSourceResolver(NewDeezerClient(transport), nil, "")
	_, _, err := r.Resolve(context.Background(), "magnet:?xt=urn:btih:abc&dn=NonExistentReleaseXYZ", "torrent")
	if err == nil {
		t.Errorf("expected error for non-existent torrent release, got nil")
	}
}

func TestDetectSource_YouTubeMusicArtist(t *testing.T) {
	r := NewSourceResolver(nil, nil, "")

	urls := []string{
		"https://music.youtube.com/channel/UC2XdaAVUannpujzv32jcouQ",
		"https://music.youtube.com/channel/UC2XdaAVUannpujzv32jcouQ/releases",
	}

	for _, u := range urls {
		src, err := r.DetectSource(u)
		if err != nil {
			t.Fatalf("DetectSource(%q) failed: %v", u, err)
		}
		if src != "youtube" {
			t.Errorf("expected source 'youtube', got %q", src)
		}
	}
}

type roundTripperFunc func(req *http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestResolve_DeezerAlbumContributors(t *testing.T) {
	mockTransport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		path := req.URL.Path
		var body string
		switch path {
		case "/album/1001":
			body = `{
				"id": 1001,
				"title": "AA LANGUAGE 2",
				"nb_tracks": 2,
				"artist": {"id": 1582524, "name": "Aarne"},
				"tracks": {
					"data": [
						{"id": 2001, "title": "Haunted House", "duration": 154, "track_position": 1, "disk_number": 1, "artist": {"id": 1582524, "name": "Aarne"}},
						{"id": 2002, "title": "4 ur girl", "duration": 176, "track_position": 2, "disk_number": 1, "artist": {"id": 1582524, "name": "Aarne"}}
					]
				}
			}`
		case "/track/2001":
			body = `{
				"id": 2001,
				"title": "Haunted House",
				"isrc": "RUB422303132",
				"contributors": [
					{"id": 1582524, "name": "Aarne", "role": "Main"},
					{"id": 14277587, "name": "Big Baby Tape", "role": "Main"},
					{"id": 8687202, "name": "Kizaru", "role": "Main"}
				]
			}`
		case "/track/2002":
			body = `{
				"id": 2002,
				"title": "4 ur girl",
				"isrc": "RUB422303134",
				"contributors": [
					{"id": 1582524, "name": "Aarne", "role": "Main"},
					{"id": 14277587, "name": "Big Baby Tape", "role": "Main"},
					{"id": 99999, "name": "Toxi$", "role": "Featured"},
					{"id": 88888, "name": "Chief Keef", "role": "Featured"}
				]
			}`
		default:
			body = `{"error": {"type": "DataException", "message": "no data", "code": 800}}`
		}

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
		}
		resp.Header.Set("Content-Type", "application/json")
		return resp, nil
	})

	deezerClient := NewDeezerClient(mockTransport)
	r := NewSourceResolver(deezerClient, nil, "")
	// Disable external feat enricher lookups during mock test
	r.featEnricher = nil

	meta, tracks, err := r.Resolve(context.Background(), "https://www.deezer.com/album/1001", "deezer")
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}

	if meta.AlbumTitle != "AA LANGUAGE 2" {
		t.Errorf("expected album title 'AA LANGUAGE 2', got %q", meta.AlbumTitle)
	}
	if meta.AlbumArtist != "Aarne" {
		t.Errorf("expected album artist 'Aarne', got %q", meta.AlbumArtist)
	}
	if len(tracks) != 2 {
		t.Fatalf("expected 2 tracks, got %d", len(tracks))
	}

	// Проверяем первый трек: Haunted House (Aarne\\Big Baby Tape\\Kizaru)
	t1 := tracks[0]
	expectedArtist1 := id3.FormatMultiValue([]string{"Aarne", "Big Baby Tape", "Kizaru"})
	if t1.Artist != expectedArtist1 {
		t.Errorf("expected t1.Artist %q, got %q", expectedArtist1, t1.Artist)
	}
	if t1.ISRC == nil || *t1.ISRC != "RUB422303132" {
		t.Errorf("expected ISRC 'RUB422303132', got %v", t1.ISRC)
	}

	// Проверяем второй трек: 4 ur girl (Aarne\\Big Baby Tape\\Toxi$\\Chief Keef)
	t2 := tracks[1]
	expectedArtist2 := id3.FormatMultiValue([]string{"Aarne", "Big Baby Tape", "Toxi$", "Chief Keef"})
	if t2.Artist != expectedArtist2 {
		t.Errorf("expected t2.Artist %q, got %q", expectedArtist2, t2.Artist)
	}
	if t2.ISRC == nil || *t2.ISRC != "RUB422303134" {
		t.Errorf("expected ISRC 'RUB422303134', got %v", t2.ISRC)
	}
}

// The former live-network regression now uses fixed candidates. It must fail
// deterministically if matching breaks instead of skipping on provider errors.
func TestFindBestMatch_MaloletkaRemix(t *testing.T) {
	m := NewAudioMatcher("")
	calls := 0
	m.SetSearchFn(func(ctx context.Context, query string) ([]YtCandidate, error) {
		calls++
		if strings.HasPrefix(query, "scsearch") {
			return nil, nil
		}
		return []YtCandidate{{ID: "fixture_remix", Title: "Макс Корж - Малолетка (Розочка Remix)", Uploader: "Макс Корж", Duration: 196, URL: "https://www.youtube.com/watch?v=fixture_remix"}}, nil
	})
	url, _, err := m.FindYouTubeMatchWithScore(context.Background(), "Малолетка (Розочка Remix)", "Макс Корж", 196)
	if err != nil || url != "https://www.youtube.com/watch?v=fixture_remix" || calls == 0 {
		t.Fatalf("match=%q calls=%d err=%v", url, calls, err)
	}
}

func TestResolve_DeezerTrackReleaseYear(t *testing.T) {
	for _, tc := range []struct {
		name      string
		trackDate string
		albumDate string
		fullDate  string
		albumID   int
		albumErr  error
		want      int
	}{
		{name: "track date wins", trackDate: "2017-06-02", albumDate: "2020-01-01", fullDate: "2021-01-01", albumID: 42, want: 2017},
		{name: "embedded album", albumDate: "2018-01-01", fullDate: "2020-01-01", albumID: 42, want: 2018},
		{name: "full album", trackDate: "0000-00-00", fullDate: "2019-10-04", albumID: 42, want: 2019},
		{name: "timeout preserves track", trackDate: "2017-01-01", albumErr: context.DeadlineExceeded, want: 2017},
		{name: "timeout leaves year unknown", albumErr: context.DeadlineExceeded},
		{name: "wrong album ignored", albumID: 99, fullDate: "2024-01-01"},
		{name: "malformed date", trackDate: "20xx-01-01", albumID: 42, fullDate: "0000-00-00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			albumRequests := 0
			client := NewDeezerClient(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				var body string
				switch req.URL.Path {
				case "/track/7":
					body = fmt.Sprintf(`{"id":7,"title":"Track","artist":{"name":"Artist"},"release_date":%q,"album":{"id":42,"title":"Album","release_date":%q}}`, tc.trackDate, tc.albumDate)
				case "/album/42":
					albumRequests++
					if tc.albumErr != nil {
						return nil, tc.albumErr
					}
					body = fmt.Sprintf(`{"id":%d,"release_date":%q,"genres":{"data":[{"name":"Rock"}]},"tracks":{"next":"https://unexpected.invalid/tracks"}}`, tc.albumID, tc.fullDate)
				default:
					t.Errorf("unexpected request: %s", req.URL)
					return nil, fmt.Errorf("unexpected request")
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}))
			client.SetBaseURL("https://deezer.test")
			r := NewSourceResolver(client, nil, "")
			r.featEnricher = nil
			meta, tracks, err := r.resolveDeezer(context.Background(), "https://www.deezer.com/track/7")
			if err != nil {
				t.Fatal(err)
			}
			if meta.Year != tc.want || len(tracks) != 1 {
				t.Fatalf("metadata year = %d, tracks = %d; want %d, 1", meta.Year, len(tracks), tc.want)
			}
			if tc.want == 0 {
				if tracks[0].Year != nil {
					t.Fatalf("unknown year must be nil: %v", *tracks[0].Year)
				}
			} else if tracks[0].Year == nil || *tracks[0].Year != tc.want {
				t.Fatalf("track year does not match %d: %+v", tc.want, tracks[0])
			}
			if albumRequests != 1 {
				t.Fatalf("expected one metadata request, got %d", albumRequests)
			}
		})
	}
}

func TestResolve_DeezerAlbumYearFallback(t *testing.T) {
	for _, tc := range []struct {
		albumDate string
		want      int
	}{
		{albumDate: "2020-01-01", want: 2020},
		{albumDate: "", want: 2017},
	} {
		t.Run(fmt.Sprint(tc.want), func(t *testing.T) {
			client := NewDeezerClient(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				var body string
				switch req.URL.Path {
				case "/album/42":
					body = fmt.Sprintf(`{"id":42,"title":"Album","artist":{"name":"Artist"},"release_date":%q,"nb_tracks":1,"tracks":{"data":[{"id":7,"title":"Track","track_position":1,"disk_number":1}]}}`, tc.albumDate)
				case "/track/7":
					body = `{"id":7,"title":"Track","release_date":"2017-02-01"}`
				default:
					t.Errorf("unexpected request: %s", req.URL)
					return nil, fmt.Errorf("unexpected request")
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}))
			client.SetBaseURL("https://deezer.test")
			r := NewSourceResolver(client, nil, "")
			r.featEnricher = nil
			_, tracks, err := r.resolveDeezer(context.Background(), "https://www.deezer.com/album/42")
			if err != nil {
				t.Fatal(err)
			}
			if len(tracks) != 1 || tracks[0].Year == nil || *tracks[0].Year != tc.want {
				t.Fatalf("expected track year %d, got %+v", tc.want, tracks)
			}
		})
	}
}
