package downloader

import (
	"testing"

	"music-manager/internal/services/resolver"
)

func TestQueueSummaryWeightedProgress(t *testing.T) {
	svc := NewService(ServiceConfig{})
	if got := svc.GetSummary().OverallProgress; got != 0 {
		t.Fatalf("empty queue progress = %v, want 0", got)
	}
	if got := svc.GetSummaryForOwner("alice").OverallProgress; got != 0 {
		t.Fatalf("empty owner progress = %v, want 0", got)
	}

	svc.AddJob(&Job{ID: "single", OwnerUserID: "alice", Status: StatusReady, TotalTracks: 1, CompletedTracks: 1, Progress: 100})
	svc.AddJob(&Job{ID: "album", OwnerUserID: "alice", Status: StatusQueued, TotalTracks: 19})
	svc.PauseQueue()

	for _, tc := range []struct {
		name string
		got  QueueSummaryResponse
	}{
		{"global", svc.GetSummary()},
		{"owner", svc.GetSummaryForOwner("alice")},
	} {
		if tc.got.OverallProgress != 5 || tc.got.TotalTracks != 20 || tc.got.CompletedTracks != 1 || tc.got.CompletedJobs != 1 || tc.got.QueuedJobs != 1 {
			t.Errorf("%s: unexpected summary: %+v", tc.name, tc.got)
		}
	}
	if !svc.GetSummary().IsPaused || svc.GetSummaryForOwner("alice").IsPaused {
		t.Fatal("queue pause visibility changed")
	}

	// Other owners contribute only to the global summary.
	svc.AddJob(&Job{ID: "foreign", OwnerUserID: "bob", Status: StatusDownloading, TotalTracks: 5, Progress: 80})
	if got := svc.GetSummary().OverallProgress; got != 20 {
		t.Errorf("global progress = %v, want 20", got)
	}
	if got := svc.GetSummaryForOwner("alice").OverallProgress; got != 5 {
		t.Errorf("alice progress = %v, want 5", got)
	}
	if got := svc.GetSummaryForOwner("bob").OverallProgress; got != 80 {
		t.Errorf("bob progress = %v, want 80", got)
	}
}

func TestQueueSummaryUnknownTrackCount(t *testing.T) {
	svc := NewService(ServiceConfig{})
	svc.AddJob(&Job{ID: "unknown", OwnerUserID: "alice", Status: StatusResolving, Progress: 20})
	svc.AddJob(&Job{ID: "queued", OwnerUserID: "alice", Status: StatusQueued})
	for _, got := range []QueueSummaryResponse{svc.GetSummary(), svc.GetSummaryForOwner("alice")} {
		if got.OverallProgress != 10 || got.TotalTracks != 0 {
			t.Fatalf("unknown track counts: %+v", got)
		}
	}

	// Once the track count is known, the actual release size determines its weight.
	job, ok := svc.GetJob("queued")
	if !ok {
		t.Fatal("queued job missing")
	}
	job.SetMetadata(resolver.ReleaseMetadata{}, make([]resolver.ResolvedTrack, 3))
	for _, got := range []QueueSummaryResponse{svc.GetSummary(), svc.GetSummaryForOwner("alice")} {
		if got.OverallProgress != 5 || got.TotalTracks != 3 {
			t.Fatalf("resolved track count: %+v", got)
		}
	}
}
