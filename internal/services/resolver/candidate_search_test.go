package resolver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestIsAllowedURL(t *testing.T) {
	tests := []struct {
		url     string
		allowed bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://youtu.be/dQw4w9WgXcQ", true},
		{"https://soundcloud.com/artist/track", true},
		{"https://artist.bandcamp.com/track/song", true},
		{"https://bandcamp.com/album/xyz", true},
		{"https://deezer.com/album/123", true},
		{"https://evil.com/malware.mp3", false},
		{"http://localhost:8080/internal", false},
		{"not-a-url", false},
		{"", false},
	}

	for _, tt := range tests {
		got := IsAllowedURL(tt.url)
		if got != tt.allowed {
			t.Errorf("IsAllowedURL(%q) = %v, want %v", tt.url, got, tt.allowed)
		}
	}
}

func TestCalculateCandidateScore(t *testing.T) {
	// 1. Точное совпадение с Topic / YT Music и delta <= 2s
	scoreExact := calculateCandidateScore(
		"Numb",
		"Linkin Park - Topic",
		"Numb",
		"Linkin Park",
		187,
		187,
		true,
		"ytmusic",
	)
	if scoreExact < 90 {
		t.Errorf("expected high score for exact topic match, got %d", scoreExact)
	}

	// 2. Slowed / Reverb штраф
	scoreSlowed := calculateCandidateScore(
		"Numb (Slowed + Reverb)",
		"Random Uploader",
		"Numb",
		"Linkin Park",
		240,
		187,
		false,
		"youtube",
	)
	if scoreSlowed >= 60 {
		t.Errorf("expected penalty for slowed/reverb version, got %d", scoreSlowed)
	}

	// 3. Remix когда в оригинале нет remix
	scoreRemix := calculateCandidateScore(
		"Numb (DJ Remix)",
		"Remixer",
		"Numb",
		"Linkin Park",
		187,
		187,
		false,
		"youtube",
	)
	if scoreRemix >= scoreExact {
		t.Errorf("expected remix score %d to be lower than exact score %d", scoreRemix, scoreExact)
	}

	// 4. Длительность сильно расходится (|Delta| > 30s)
	scoreDurationMismatch := calculateCandidateScore(
		"Numb",
		"Linkin Park",
		"Numb",
		"Linkin Park",
		300,
		187,
		false,
		"youtube",
	)
	if scoreDurationMismatch >= scoreExact {
		t.Errorf("expected duration mismatch to have lower score, got %d", scoreDurationMismatch)
	}
}

func TestSearchMultiCandidates_EmptyQuery(t *testing.T) {
	matcher := NewAudioMatcher("")
	_, err := matcher.SearchMultiCandidates(context.Background(), "", "", 0, "")
	if err == nil {
		t.Error("expected error on empty query, got nil")
	}
}

func TestSearchMultiCandidatesCachesRepeatedQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	matcher := NewAudioMatcher("")
	matcher.SetYtMusicClient(NewYouTubeMusicClient(server.URL))
	var searches atomic.Int32
	matcher.SetSearchFn(func(_ context.Context, query string) ([]YtCandidate, error) {
		searches.Add(1)
		if strings.HasPrefix(query, "scsearch") {
			return []YtCandidate{{Title: "Song", Channel: "Artist", Duration: 180, URL: "https://soundcloud.com/artist/song"}}, nil
		}
		return nil, nil
	})
	first, err := matcher.SearchMultiCandidatesWithLimit(t.Context(), "Artist", "Song", 180, "", 10)
	if err != nil || len(first) != 1 || searches.Load() != 2 {
		t.Fatalf("first search: items=%+v err=%v calls=%d", first, err, searches.Load())
	}
	second, err := matcher.SearchMultiCandidatesWithLimit(t.Context(), "Artist", "Song", 180, "", 10)
	if err != nil || len(second) != 1 || searches.Load() != 2 {
		t.Fatalf("cache hit: items=%+v err=%v calls=%d", second, err, searches.Load())
	}
	_, err = matcher.SearchMultiCandidatesWithLimit(t.Context(), "Artist", "Song", 180, "", 30)
	if err != nil || searches.Load() != 4 {
		t.Fatalf("different limit reused cache: err=%v calls=%d", err, searches.Load())
	}
	_, err = matcher.SearchMultiCandidates(t.Context(), "Artist", "Song", 180)
	if err != nil || searches.Load() != 6 {
		t.Fatalf("automatic search reused manual timeout: err=%v calls=%d", err, searches.Load())
	}
}
