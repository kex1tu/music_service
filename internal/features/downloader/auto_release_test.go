package downloader

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"music-manager/internal/testkit"

	"music-manager/internal/services/resolver"
)

func TestQueueWaitsForManualReleaseSource(t *testing.T) {
	setupFeatureMockMediaBinaries(t)
	fixture := httptest.NewServer(http.NotFoundHandler())
	defer fixture.Close()
	searcher := resolver.NewSoundCloudSetSearcher("")
	const audioURL = "https://soundcloud.com/vega/home"
	lookups := 0
	searcher.SetCustomSearchFunc(func(_ context.Context, artist, album string, _ int) ([]resolver.AlbumReleaseCandidate, error) {
		lookups++
		return []resolver.AlbumReleaseCandidate{{
			Title: album, Artist: artist, PlaylistID: "https://soundcloud.com/vega/sets/night",
			Tracks: []resolver.AlbumTrackCandidate{{Title: "Home", Artist: artist, Duration: 180, DirectURL: audioURL}},
		}}, nil
	})
	sourceResolver := resolver.NewSourceResolver(nil, nil, "")
	sourceResolver.SetFullReleaseMatcher(resolver.NewFullReleaseMatcher(resolver.NewYouTubeMusicClient(fixture.URL), searcher))

	env := testkit.NewEnv(t)
	repo := NewRepository(env.DB.Conn())
	service := NewService(ServiceConfig{Resolver: sourceResolver, TmpSandbox: env.TmpSandbox, MusicSandbox: env.MusicSandbox, Repo: repo})
	job := &Job{ID: "auto-release", Source: "deezer", URL: "https://www.deezer.com/album/123",
		AlbumMetadata:        resolver.ReleaseMetadata{AlbumTitle: "Night", AlbumArtist: "Vega", TotalTracks: 1},
		SelectedTrackIndices: []int{0},
		Tracks:               []resolver.ResolvedTrack{{TrackID: "dz_1", TrackNumber: 1, Title: "Home", Artist: "Vega", Duration: 180}},
	}
	service.executeRegular(t.Context(), job)
	snap := job.Snapshot()
	if lookups != 0 || snap.Status != StatusWaitingSource || snap.Tracks[0].AudioSourceURL != "" || snap.Tracks[0].Status != "waiting_source" {
		t.Fatalf("source selected without user: %+v, tracks: %+v, lookup count: %d", snap, snap.Tracks, lookups)
	}
	if err := repo.SaveJob(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.GetJob(t.Context(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	service.executeRegular(t.Context(), loaded)
	retry := loaded.Snapshot()
	if lookups != 0 || retry.Status != StatusWaitingSource || retry.Tracks[0].AudioSourceURL != "" {
		t.Fatalf("retry selected source without user: %+v, tracks: %+v, lookup count: %d", retry, retry.Tracks, lookups)
	}

	manual := job.Snapshot()
	manual.ID = "manual-release"
	const manualURL = "https://soundcloud.com/vega/another"
	selectManualSource(&manual.Tracks[0], manualURL, resolver.PolicyRelease)
	service.executeRegular(t.Context(), manual)
	selected := manual.Snapshot().Tracks[0]
	if lookups != 0 || selected.AudioSourceURL != manualURL || selected.VersionStatus != "manual" || manual.Snapshot().Status != StatusReady {
		t.Fatalf("manual source replaced: %+v, lookup count: %d", selected, lookups)
	}

	historical := job.Snapshot()
	historical.ID = "historical-auto-release"
	historical.Tracks[0].AudioSourceURL = audioURL
	historical.Tracks[0].VersionStatus = resolver.AutoReleaseVersionStatus
	service.executeRegular(t.Context(), historical)
	if got := historical.Snapshot(); lookups != 0 || got.Status != StatusReady || got.Tracks[0].AudioSourceURL != audioURL {
		t.Fatalf("saved source lost: %+v, lookup count: %d", got, lookups)
	}
}

func TestQueueSingleWaitsForManualSource(t *testing.T) {
	setupFeatureMockMediaBinaries(t)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer fixture.Close()
	searcher := resolver.NewSoundCloudSetSearcher("")
	searcher.SetCustomSearchFunc(func(context.Context, string, string, int) ([]resolver.AlbumReleaseCandidate, error) {
		return nil, nil
	})
	matcher := resolver.NewAudioMatcher("")
	matcher.SetYtMusicClient(resolver.NewYouTubeMusicClient(fixture.URL))
	trackLookups := 0
	matcher.SetSearchFn(func(_ context.Context, query string) ([]resolver.YtCandidate, error) {
		if strings.HasPrefix(query, "scsearch") {
			trackLookups++
			return []resolver.YtCandidate{{Title: "5орка", Channel: "Русский Канье", Duration: 180, URL: "https://soundcloud.com/russkiy-kanye/5orka"}}, nil
		}
		return nil, nil
	})
	sourceResolver := resolver.NewSourceResolver(nil, matcher, "")
	sourceResolver.SetFullReleaseMatcher(resolver.NewFullReleaseMatcher(resolver.NewYouTubeMusicClient(fixture.URL), searcher))
	env := testkit.NewEnv(t)
	service := NewService(ServiceConfig{Resolver: sourceResolver, TmpSandbox: env.TmpSandbox, MusicSandbox: env.MusicSandbox})
	job := &Job{ID: "single-track-search", Source: "deezer", URL: "https://www.deezer.com/album/123",
		AlbumMetadata:        resolver.ReleaseMetadata{AlbumTitle: "5орка", AlbumArtist: "Русский Канье", TotalTracks: 1},
		SelectedTrackIndices: []int{0},
		Tracks:               []resolver.ResolvedTrack{{TrackID: "dz_1", TrackNumber: 1, Title: "5орка", Artist: "Русский Канье", Duration: 180}},
	}
	service.executeRegular(t.Context(), job)
	snap := job.Snapshot()
	if trackLookups != 0 || snap.Status != StatusWaitingSource || snap.Tracks[0].AudioSourceURL != "" || snap.Tracks[0].Status != "waiting_source" {
		t.Fatalf("single source selected without user: job=%+v tracks=%+v lookups=%d", snap, snap.Tracks, trackLookups)
	}
}
