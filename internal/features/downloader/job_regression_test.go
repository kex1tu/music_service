package downloader

import (
	"encoding/json"
	"strings"
	"testing"

	"music-manager/internal/services/resolver"
)

func TestJob_Methods(t *testing.T) {
	job := &Job{
		ID:     "method-test",
		Status: StatusQueued,
	}

	cancelled := false
	job.SetCancelFunc(func() {
		cancelled = true
	})
	job.Cancel()
	if !cancelled {
		t.Errorf("expected cancel func to be called")
	}
	job.SetStatus(StatusCancelled)
	if job.Status != StatusCancelled {
		t.Errorf("expected StatusCancelled, got %s", job.Status)
	}

	job.SetStepAndStatus("Downloading audio", StatusDownloading)
	if job.CurrentStep != "Downloading audio" || job.Status != StatusDownloading {
		t.Errorf("SetStepAndStatus failed: status=%s, step=%s", job.Status, job.CurrentStep)
	}

	job.SetCurrentStep("Processing tags")
	if job.CurrentStep != "Processing tags" {
		t.Errorf("SetCurrentStep failed: %s", job.CurrentStep)
	}

	job.SetReady(5, 5)
	if job.Status != StatusReady || job.Progress != 100.0 {
		t.Errorf("SetReady failed: status=%s, progress=%f", job.Status, job.Progress)
	}

	meta := resolver.ReleaseMetadata{
		AlbumTitle:  "Test Release",
		AlbumArtist: "Test Artist",
		Year:        2024,
	}
	tracks := []resolver.ResolvedTrack{{Title: "Track 1"}}
	job.SetMetadata(meta, tracks)
	if job.AlbumTitle == nil || *job.AlbumTitle != "Test Release" {
		t.Errorf("SetMetadata failed: albumTitle=%v", job.AlbumTitle)
	}
	if job.ArtistName == nil || *job.ArtistName != "Test Artist" {
		t.Errorf("SetMetadata failed: artistName=%v", job.ArtistName)
	}
	if job.TotalTracks != 1 {
		t.Errorf("expected 1 total track, got %d", job.TotalTracks)
	}

	job.SetCoverPath("cover.jpg")
	if job.CoverRelativePath != "cover.jpg" {
		t.Errorf("SetCoverPath failed: %s", job.CoverRelativePath)
	}
}

func TestJob_SetPartialReady(t *testing.T) {
	mgr := NewService(ServiceConfig{})

	job := &Job{
		ID:              "j-partial",
		Status:          StatusDownloading,
		TotalTracks:     10,
		CompletedTracks: 8,
		Tracks: []resolver.ResolvedTrack{
			{TrackNumber: 1, Status: "ready"},
			{TrackNumber: 2, Status: "waiting_source"},
		},
	}
	mgr.AddJob(job)

	job.SetPartialReady(9, 10)

	snap := job.Snapshot()
	if snap.Status != StatusPartialReady {
		t.Errorf("expected status %s, got %s", StatusPartialReady, snap.Status)
	}
	if snap.Progress != 100.0 {
		t.Errorf("expected progress 100.0, got %f", snap.Progress)
	}
	if snap.CompletedTracks != 9 {
		t.Errorf("expected completed tracks 9, got %d", snap.CompletedTracks)
	}
	expectedStep := "Готов частично (9/10 готово, требуется выбор источника)"
	if snap.CurrentStep != expectedStep {
		t.Errorf("expected step %q, got %q", expectedStep, snap.CurrentStep)
	}

	summary := mgr.GetSummary()
	if summary.CompletedJobs != 1 {
		t.Errorf("expected summary.CompletedJobs to count PARTIAL_READY, got %d", summary.CompletedJobs)
	}
}

func TestTrack_MatchScoreAndLowMatch(t *testing.T) {
	job := &Job{
		ID:          "job-low-match",
		Status:      StatusDownloading,
		TotalTracks: 2,
		Tracks: []resolver.ResolvedTrack{
			{
				TrackNumber: 1,
				Title:       "Track Low Match",
				Status:      "downloading",
				MatchScore:  62.5,
				IsLowMatch:  true,
			},
			{
				TrackNumber: 2,
				Title:       "Track High Match",
				Status:      "ready",
				MatchScore:  95.0,
				IsLowMatch:  false,
			},
		},
	}

	snap := job.Snapshot()
	if len(snap.Tracks) != 2 {
		t.Fatalf("expected 2 tracks, got %d", len(snap.Tracks))
	}
	if !snap.Tracks[0].IsLowMatch || snap.Tracks[0].MatchScore != 62.5 {
		t.Errorf("expected track 0 low match with score 62.5, got low=%v, score=%f", snap.Tracks[0].IsLowMatch, snap.Tracks[0].MatchScore)
	}
	if snap.Tracks[1].IsLowMatch || snap.Tracks[1].MatchScore != 95.0 {
		t.Errorf("expected track 1 high match with score 95.0, got low=%v, score=%f", snap.Tracks[1].IsLowMatch, snap.Tracks[1].MatchScore)
	}

	data, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("failed to marshal job: %v", err)
	}
	jsonStr := string(data)
	if !strings.Contains(jsonStr, `"is_low_match":true`) {
		t.Errorf("expected json to contain is_low_match:true, got %s", jsonStr)
	}
	if !strings.Contains(jsonStr, `"match_score":62.5`) {
		t.Errorf("expected json to contain match_score:62.5, got %s", jsonStr)
	}
}
