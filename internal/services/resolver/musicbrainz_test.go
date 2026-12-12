package resolver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMusicBrainzClient_SearchArtistsPublicAndCached(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/artist" || r.URL.Query().Get("query") != "Queen" || r.Header.Get("Authorization") != "" || r.Header.Get("User-Agent") == "" {
			t.Errorf("unexpected public artist request: %s %s", r.URL.String(), r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"artists":[{"id":"artist-mbid","name":"Queen","score":100}]}`))
	}))
	defer server.Close()
	client := NewMusicBrainzClient("legacy-token")
	client.SetBaseURL(server.URL)
	for i := 0; i < 2; i++ {
		artists, err := client.SearchArtists(context.Background(), " Queen ")
		if err != nil || len(artists) != 1 || artists[0].ID != "artist-mbid" || artists[0].Name != "Queen" {
			t.Fatalf("artists = %+v, %v", artists, err)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("cached search made %d requests", got)
	}
}

func TestMusicBrainzClient_CoverSearchSharesPublicLimiter(t *testing.T) {
	var times []time.Time
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		times = append(times, time.Now())
		if r.Header.Get("Authorization") != "" {
			t.Error("public search sent Authorization")
		}
		if r.URL.Path == "/artist" {
			_, _ = w.Write([]byte(`{"artists":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"releases":[]}`))
	}))
	defer server.Close()
	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	if _, err := client.SearchArtists(context.Background(), "Queen"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.SearchReleasesWithClient(context.Background(), "release:Queen", server.Client()); err != nil {
		t.Fatal(err)
	}
	if len(times) != 2 || times[1].Sub(times[0]) < time.Second {
		t.Fatalf("requests were not spaced by one second: %v", times)
	}
}

type delayedFirstTransport struct {
	base    http.RoundTripper
	calls   atomic.Int32
	entered chan struct{}
}

func (t *delayedFirstTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.calls.Add(1) == 1 {
		close(t.entered)
		select {
		case <-time.After(1200 * time.Millisecond):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	return t.base.RoundTrip(req)
}

func TestMusicBrainzClient_LimiterCountsActualHTTPRequests(t *testing.T) {
	var mu sync.Mutex
	var arrived []time.Time
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		arrived = append(arrived, time.Now())
		mu.Unlock()
		_, _ = w.Write([]byte(`{"artists":[]}`))
	}))
	defer server.Close()
	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	transport := &delayedFirstTransport{base: server.Client().Transport, entered: make(chan struct{})}
	client.client = &http.Client{Transport: transport}
	firstDone := make(chan error, 1)
	go func() { _, err := client.SearchArtists(context.Background(), "first"); firstDone <- err }()
	<-transport.entered
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if _, err := client.SearchArtists(ctx, "cancelled"); err != context.Canceled || time.Since(started) > 250*time.Millisecond {
		t.Fatalf("queued cancellation = %v after %s", err, time.Since(started))
	}
	if _, err := client.SearchArtists(context.Background(), "second"); err != nil {
		t.Fatal(err)
	}
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(arrived) != 2 || arrived[1].Sub(arrived[0]) < time.Second {
		t.Fatalf("HTTP arrivals were not spaced by one second: %v", arrived)
	}
}

func TestMusicBrainzClient_EmptyDiscographyIsArray(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"release-groups":[]}`))
	}))
	defer server.Close()
	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	releases, err := client.GetArtistReleaseGroups(context.Background(), "artist-mbid")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(releases)
	if err != nil || string(encoded) != "[]" {
		t.Fatalf("empty discography = %s, %v", encoded, err)
	}
}

func TestMusicBrainzClient_SearchReleases(t *testing.T) {
	var requestCount int32
	var capturedAuth string
	var capturedUserAgent string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requestCount, 1)
		capturedAuth = r.Header.Get("Authorization")
		capturedUserAgent = r.Header.Get("User-Agent")

		if !strings.Contains(r.URL.Path, "/release") {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"count": 1,
			"releases": [
				{
					"id": "mbid-12345",
					"score": 100,
					"title": "A Night at the Opera",
					"status": "Official",
					"date": "1975-11-21",
					"country": "GB",
					"track-count": 12,
					"artist-credit": [
						{"name": "Queen", "joinphrase": " feat. "},
						{"name": "David Bowie", "joinphrase": ""}
					],
					"cover-art-archive": {
						"front": true,
						"count": 1
					},
					"label-info": [
						{
							"label": {"name": "EMI"}
						}
					]
				}
			]
		}`)
	}))
	defer server.Close()

	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	client.SetCoverArtBaseURL("http://mock-cover.art/release")
	client.minInterval = 0 // Для быстрого выполнения тестов

	ctx := context.Background()
	results, err := client.SearchReleases(ctx, "Queen")
	if err != nil {
		t.Fatalf("unexpected search error: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	rel := results[0]
	if rel.ID != "mbid-12345" {
		t.Errorf("expected ID mbid-12345, got %s", rel.ID)
	}
	if rel.Title != "A Night at the Opera" {
		t.Errorf("expected title 'A Night at the Opera', got %s", rel.Title)
	}
	if rel.Artist != "Queen\\\\David Bowie" {
		t.Errorf("expected artist 'Queen\\\\David Bowie', got %s", rel.Artist)
	}
	if rel.Year != 1975 {
		t.Errorf("expected year 1975, got %d", rel.Year)
	}
	if rel.Label != "EMI" {
		t.Errorf("expected label EMI, got %s", rel.Label)
	}
	if rel.CoverURL != "http://mock-cover.art/release/mbid-12345/front-500.jpg" {
		t.Errorf("expected cover URL http://mock-cover.art/release/mbid-12345/front-500.jpg, got %s", rel.CoverURL)
	}

	if capturedAuth != "" {
		t.Errorf("public MusicBrainz search must not require OAuth, got Authorization header %q", capturedAuth)
	}
	if !strings.Contains(capturedUserAgent, "MusicManager") {
		t.Errorf("expected user-agent with MusicManager, got %s", capturedUserAgent)
	}

	// Проверяем кэширование: второй запрос должен вернуть те же данные без повторного сетевого вызова
	cachedResults, err := client.SearchReleases(ctx, "Queen")
	if err != nil {
		t.Fatalf("unexpected cached search error: %v", err)
	}
	if len(cachedResults) != 1 {
		t.Fatalf("expected 1 cached result, got %d", len(cachedResults))
	}
	if atomic.LoadInt32(&requestCount) != 1 {
		t.Errorf("expected request count 1 due to cache, got %d", atomic.LoadInt32(&requestCount))
	}
}

// TestMusicBrainzClient_GetArtistReleaseGroupsUsesSharedRateLimit verifies that
// concurrent artist discography requests are serialized by the same public API
// limiter used by release search and release details.
func TestMusicBrainzClient_GetArtistReleaseGroupsUsesSharedRateLimit(t *testing.T) {
	var (
		mu        sync.Mutex
		requestAt []time.Time
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestAt = append(requestAt, time.Now())
		mu.Unlock()
		if r.URL.Path != "/release-group" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Errorf("anonymous discography request unexpectedly sent Authorization header")
		}
		if !strings.Contains(r.Header.Get("User-Agent"), "MusicManager") {
			t.Errorf("missing MusicBrainz User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"release-groups":[{"id":"release-group-1","title":"Test Album","primary-type":"Album","first-release-date":"2020-01-01","artist-credit":[{"name":"Test Artist","artist":{"id":"artist-1","name":"Test Artist"}}]}]}`)
	}))
	defer server.Close()

	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)

	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for _, artistID := range []string{"artist-1", "artist-2", "artist-3"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			results, err := client.GetArtistReleaseGroups(context.Background(), id)
			if err == nil && (len(results) != 1 || results[0].ID != "release-group-1") {
				err = fmt.Errorf("unexpected artist release groups for %s: %+v", id, results)
			}
			errs <- err
		}(artistID)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requestAt) != 3 {
		t.Fatalf("expected 3 requests, got %d", len(requestAt))
	}
	for i := 1; i < len(requestAt); i++ {
		if elapsed := requestAt[i].Sub(requestAt[i-1]); elapsed < time.Second {
			t.Fatalf("MusicBrainz requests were only %s apart; want at least %s", elapsed, time.Second)
		}
	}
}

// TestMusicBrainzClient_GetArtistReleaseGroupsCacheDoesNotConsumeRateLimit
// verifies repeated artist lookups use the client cache.

func TestMusicBrainzClient_WaitRateLimitHonorsContextCancellation(t *testing.T) {
	client := NewMusicBrainzClient("")
	client.lastRequest = time.Now()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	err := client.waitRateLimit(ctx)
	if err != context.Canceled {
		t.Fatalf("expected context cancellation while waiting for rate limit, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 250*time.Millisecond {
		t.Fatalf("cancelled rate-limit wait took too long: %s", elapsed)
	}
}

func TestMusicBrainzClient_LegacyTokenDoesNotRelaxPublicRateLimit(t *testing.T) {
	client := NewMusicBrainzClient("legacy-personal-token")
	if client.minInterval < time.Second {
		t.Fatalf("legacy personal token relaxed public MusicBrainz rate limit to %s", client.minInterval)
	}
}

func TestMusicBrainzClient_GetArtistReleaseGroupsCacheDoesNotConsumeRateLimit(t *testing.T) {
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"release-groups":[{"id":"release-group-1","title":"Test Album","primary-type":"Album","first-release-date":"2020-01-01","artist-credit":[{"name":"Test Artist","artist":{"id":"artist-1","name":"Test Artist"}}]}]}`)
	}))
	defer server.Close()

	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	for i := 0; i < 2; i++ {
		if _, err := client.GetArtistReleaseGroups(context.Background(), "artist-1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := requestCount.Load(); got != 1 {
		t.Fatalf("expected one network request after cache hit, got %d", got)
	}
}

func TestMusicBrainzClient_GetRelease(t *testing.T) {
	var capturedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		if !strings.Contains(r.URL.Path, "/release/mbid-album-999") {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"id": "mbid-album-999",
			"title": "Random Access Memories",
			"date": "2013-05-17",
			"artist-credit": [
				{"name": "Daft Punk", "joinphrase": ""}
			],
			"cover-art-archive": {
				"front": true,
				"count": 2
			},
			"genres": [
				{"name": "Electronic"},
				{"name": "Disco"}
			],
			"label-info": [
				{"label": {"name": "Columbia"}}
			],
			"media": [
				{
					"position": 1,
					"format": "CD",
					"track-count": 2,
					"tracks": [
						{
							"id": "t-1",
							"position": 1,
							"number": "1",
							"title": "Give Life Back to Music",
							"length": 275000,
							"artist-credit": [
								{"name": "Daft Punk", "joinphrase": ""}
							],
							"recording": {
								"id": "rec-1",
								"title": "Give Life Back to Music",
								"isrcs": ["USQX91300105"]
							}
						},
						{
							"id": "t-2",
							"position": 2,
							"number": "2",
							"title": "Get Lucky",
							"length": 369000,
							"artist-credit": [
								{"name": "Daft Punk", "joinphrase": " feat. "},
								{"name": "Pharrell Williams", "joinphrase": ""}
							],
							"recording": {
								"id": "rec-2",
								"title": "Get Lucky",
								"isrcs": ["USQX91300108"]
							}
						}
					]
				}
			]
		}`)
	}))
	defer server.Close()

	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	client.SetCoverArtBaseURL("https://coverartarchive.org/release")
	client.minInterval = 0

	ctx := context.Background()
	rel, err := client.GetRelease(ctx, "mbid-album-999")
	if err != nil {
		t.Fatalf("unexpected GetRelease error: %v", err)
	}

	if capturedAuth != "" {
		t.Errorf("public MusicBrainz release details must not require OAuth, got Authorization header %q", capturedAuth)
	}
	if rel.ID != "mbid-album-999" {
		t.Errorf("expected ID mbid-album-999, got %s", rel.ID)
	}
	if rel.Title != "Random Access Memories" {
		t.Errorf("expected title 'Random Access Memories', got %s", rel.Title)
	}
	if rel.Artist != "Daft Punk" {
		t.Errorf("expected artist 'Daft Punk', got %s", rel.Artist)
	}
	if rel.Year != 2013 {
		t.Errorf("expected year 2013, got %d", rel.Year)
	}
	if rel.Genre != "Electronic" {
		t.Errorf("expected genre 'Electronic', got %s", rel.Genre)
	}
	if len(rel.Tracks) != 2 {
		t.Fatalf("expected 2 tracks, got %d", len(rel.Tracks))
	}

	t1 := rel.Tracks[0]
	if t1.TrackNumber != 1 || t1.DiscNumber != 1 || t1.Title != "Give Life Back to Music" {
		t.Errorf("track 1 mismatch: %+v", t1)
	}
	if t1.Duration != 275 {
		t.Errorf("expected duration 275s, got %d", t1.Duration)
	}
	if t1.ISRC != "USQX91300105" {
		t.Errorf("expected ISRC USQX91300105, got %s", t1.ISRC)
	}

	t2 := rel.Tracks[1]
	if t2.Title != "Get Lucky" || t2.Artist != "Daft Punk\\\\Pharrell Williams" {
		t.Errorf("track 2 mismatch: %+v", t2)
	}
	if len(t2.Artists) != 2 || t2.Artists[1] != "Pharrell Williams" {
		t.Errorf("expected 2 artists in slice, got %+v", t2.Artists)
	}
}

func TestMusicBrainzClient_ErrorHandling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error": "rate limit exceeded"}`, http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := NewMusicBrainzClient("")
	client.SetBaseURL(server.URL)
	client.minInterval = 0

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := client.SearchReleases(ctx, "Queen")
	if err == nil {
		t.Fatal("expected error on 503, got nil")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("expected error containing 503, got %v", err)
	}
}
