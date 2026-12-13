package resolver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBindAutomaticSingleTrackFallsBackFromMissingRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	matcher := NewAudioMatcher("")
	matcher.SetYtMusicClient(NewYouTubeMusicClient(server.URL))
	matcher.SetSearchFn(func(_ context.Context, query string) ([]YtCandidate, error) {
		if strings.HasPrefix(query, "scsearch") {
			return []YtCandidate{{Title: "5орка", Channel: "Русский Канье", Duration: 180, URL: "https://soundcloud.com/russkiy-kanye/5orka"}}, nil
		}
		return nil, nil
	})
	r := NewSourceResolver(nil, matcher, "")
	searcher := NewSoundCloudSetSearcher("")
	searcher.SetCustomSearchFunc(func(context.Context, string, string, int) ([]AlbumReleaseCandidate, error) { return nil, nil })
	r.SetFullReleaseMatcher(NewFullReleaseMatcher(NewYouTubeMusicClient(server.URL), searcher))
	tracks := []ResolvedTrack{{Title: "5орка", Artist: "Русский Канье", Duration: 180}}
	meta := &ReleaseMetadata{AlbumTitle: "5орка", AlbumArtist: "Русский Канье"}
	match, err := r.BindAutomaticRelease(t.Context(), "https://www.deezer.com/album/123", meta, tracks)
	if err != nil || match != nil {
		t.Fatalf("release match = %+v, %v; want no release", match, err)
	}
	trackMatch, err := r.BindAutomaticSingleTrack(t.Context(), "https://www.deezer.com/album/123", meta, tracks)
	if err != nil || trackMatch == nil || tracks[0].AudioSourceURL != "https://soundcloud.com/russkiy-kanye/5orka" || tracks[0].VersionStatus != AutoReleaseVersionStatus {
		t.Fatalf("track match = %+v, %v; track = %+v", trackMatch, err, tracks[0])
	}
}

func TestSelectAutomaticSingleTrackRejectsWeakAndAmbiguous(t *testing.T) {
	target := ResolvedTrack{Title: "5орка", Artist: "Русский Канье", Duration: 180}
	items := RankCandidateItems([]CandidateTrackItem{
		{Title: "5орка", Uploader: "Русский Канье", Duration: 180, URL: "https://soundcloud.com/artist/one", Source: "soundcloud"},
		{Title: "5орка", Uploader: "Русский Канье", Duration: 180, URL: "https://soundcloud.com/artist/two", Source: "soundcloud"},
	}, target.Title, target.Artist, target.Duration, PolicyRelease)
	if got := selectAutomaticSingleTrack(items, target); got != nil {
		t.Fatalf("ambiguous match: %+v", got)
	}
	if got := selectAutomaticSingleTrack(RankCandidateItems([]CandidateTrackItem{{Title: "Other", Uploader: "Русский Канье", Duration: 180, URL: "https://soundcloud.com/artist/other", Source: "soundcloud"}}, target.Title, target.Artist, target.Duration, PolicyRelease), target); got != nil {
		t.Fatalf("weak match: %+v", got)
	}
	explicit := ResolvedTrack{Title: "5орка (Explicit)", Artist: "Русский Канье", Duration: 180}
	unknownVersion := RankCandidateItems([]CandidateTrackItem{{Title: "5орка", Uploader: "Русский Канье", Duration: 180, URL: "https://soundcloud.com/artist/unknown", Source: "soundcloud"}}, explicit.Title, explicit.Artist, explicit.Duration, PolicyRelease)
	if got := selectAutomaticSingleTrack(unknownVersion, explicit); got != nil {
		t.Fatalf("unknown version selected for explicit target: %+v", got)
	}
}

func TestSelectAutomaticSingleTrackMissingGuestCredit(t *testing.T) {
	target := ResolvedTrack{Title: "СЕКЦИЯ БОКСА", Artist: "Turbosh\\АХ", Duration: 177}
	for _, tc := range []struct {
		name     string
		title    string
		artist   string
		duration int
		want     bool
	}{
		{"same recording", "СЕКЦИЯ БОКСА", "Turbosh", 178, true},
		{"five seconds", "СЕКЦИЯ БОКСА", "Turbosh", 182, true},
		{"different title", "Бокс", "Turbosh", 178, false},
		{"different artist", "СЕКЦИЯ БОКСА", "Other", 178, false},
		{"different duration", "СЕКЦИЯ БОКСА", "Turbosh", 183, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := RankCandidateItems([]CandidateTrackItem{{Title: tc.title, Uploader: tc.artist, Duration: tc.duration, URL: "https://soundcloud.com/turbosh/boxing", Source: "soundcloud"}}, target.Title, target.Artist, target.Duration, PolicyRelease)
			if got := selectAutomaticSingleTrack(items, target); (got != nil) != tc.want {
				t.Fatalf("selected %+v, want %v; evaluation %+v", got, tc.want, items[0].Evaluation)
			}
		})
	}
}
