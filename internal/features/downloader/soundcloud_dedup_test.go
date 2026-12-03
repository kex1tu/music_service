package downloader

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"music-manager/internal/db"
)

func TestSoundCloudEnqueueIsAtomicAndReusableAfterDelete(t *testing.T) {
	ctx := context.Background()
	service := NewService(ServiceConfig{})
	const workers = 24
	ids := make(chan string, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job, err := service.CreateJob(ctx, "https://www.soundcloud.com/artist/track?in=artist/set", "soundcloud")
			if err != nil {
				errs <- err
				return
			}
			ids <- job.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	first := ""
	for id := range ids {
		if first == "" {
			first = id
		} else if id != first {
			t.Fatalf("concurrent requests created different jobs: %s and %s", first, id)
		}
	}
	if got := service.GetSortedJobSnapshots(); len(got) != 1 {
		t.Fatalf("expected one job, got %d", len(got))
	}
	for _, status := range []JobStatus{StatusReady, StatusError, StatusCancelled} {
		service.jobs[first].SetStatus(status)
		job, err := service.CreateJob(ctx, "https://soundcloud.com/artist/track/", "soundcloud")
		if err != nil || job.ID != first {
			t.Fatalf("status %s did not reuse job: %+v, %v", status, job, err)
		}
	}
	if err := service.DeleteJob(ctx, first); err != nil {
		t.Fatal(err)
	}
	job, err := service.CreateJob(ctx, "https://soundcloud.com/artist/track", "soundcloud")
	if err != nil || job.ID == first {
		t.Fatalf("deleted permalink was not reusable: %+v, %v", job, err)
	}
}

func TestSoundCloudBatchDeduplicatesWithinAndAcrossRequests(t *testing.T) {
	service := NewService(ServiceConfig{})
	jobs, queued, err := service.CreateBatchJobsWithCount(t.Context(), []string{
		"https://soundcloud.com/artist/track",
		"https://www.soundcloud.com/artist/track?share=1",
		"https://soundcloud.com/artist/sets/album",
		"https://deezer.com/album/1",
		"https://deezer.com/album/1",
	}, "auto")
	if err != nil || queued != 4 || len(jobs) != 5 || jobs[0].ID != jobs[1].ID || jobs[3].ID == jobs[4].ID {
		t.Fatalf("unexpected batch result: queued=%d jobs=%+v err=%v", queued, jobs, err)
	}
	again, queued, err := service.CreateBatchJobsWithCount(t.Context(), []string{"https://soundcloud.com/artist/sets/album"}, "soundcloud")
	if err != nil || queued != 0 || again[0].ID != jobs[2].ID {
		t.Fatalf("existing result not returned: queued=%d jobs=%+v err=%v", queued, again, err)
	}
}

func TestSoundCloudDedupAfterQueueRestart(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "queue.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	first := NewService(ServiceConfig{Repo: NewRepository(database.Conn())})
	job, err := first.CreateJob(t.Context(), "https://soundcloud.com/artist/track", "soundcloud")
	if err != nil {
		t.Fatal(err)
	}
	first.Close()
	second := NewService(ServiceConfig{Repo: NewRepository(database.Conn())})
	second.PauseQueue()
	if err := second.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	repeated, err := second.CreateJob(t.Context(), "https://soundcloud.com/artist/track", "soundcloud")
	if err != nil || repeated.ID != job.ID {
		t.Fatalf("restart lost deduplication: %+v, %v", repeated, err)
	}
}
