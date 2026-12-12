package downloader

import (
	"context"
	"reflect"
	"testing"

	"music-manager/internal/services/resolver"
)

func TestGetJobTrackPathsOnlyReturnsConvertedPathsFromReadyTracks(t *testing.T) {
	service := &Service{jobs: make(map[string]*Job)}
	validPath := "job-ready/converted/1.mp3"
	job := &Job{
		ID: "job-ready",
		Status: StatusPartialReady,
		Tracks: []resolver.ResolvedTrack{
			{TrackID: "ready", ConvertedPath: &validPath, Status: "ready"},
			{TrackID: "failed", ConvertedPath: queueTestStringPointer("job-ready/converted/2.mp3"), Status: "error"},
			{TrackID: "raw", ConvertedPath: queueTestStringPointer("job-ready/raw/3.mp3"), Status: "ready"},
			{TrackID: "other-job", ConvertedPath: queueTestStringPointer("job-other/converted/4.mp3"), Status: "ready"},
			{TrackID: "traversal", ConvertedPath: queueTestStringPointer("job-ready/converted/../../other/5.mp3"), Status: "ready"},
		},
	}
	service.AddJob(job)

	got, err := service.GetJobTrackPaths(context.Background(), job.ID)
	if err != nil {
		t.Fatalf("GetJobTrackPaths returned error: %v", err)
	}
	if !reflect.DeepEqual(got, []string{validPath}) {
		t.Fatalf("GetJobTrackPaths = %#v, want only %#v", got, []string{validPath})
	}
}

func TestGetJobTrackPathsRejectsNonReadyJobs(t *testing.T) {
	service := &Service{jobs: make(map[string]*Job)}
	converted := "job-active/converted/1.mp3"
	service.AddJob(&Job{
		ID: "job-active",
		Status: StatusDownloading,
		Tracks: []resolver.ResolvedTrack{{TrackID: "active", ConvertedPath: &converted, Status: "ready"}},
	})

	got, err := service.GetJobTrackPaths(context.Background(), "job-active")
	if err != nil {
		t.Fatalf("GetJobTrackPaths returned error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("non-ready job exposed staged paths: %#v", got)
	}
}

func queueTestStringPointer(value string) *string {
	return &value
}
