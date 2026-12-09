package downloader

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"music-manager/internal/db"
)

func TestRadarDownloadAtomicReceiptAndReplay(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "radar.db")
	database, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { database.Close() }()
	const url = "https://www.deezer.com/album/42"
	release := &db.RadarReleaseEntity{
		ArtistName: "Artist", Title: "Album", ReleaseType: "album",
		SourceURL: url, Status: "new", IsRadar: true,
	}
	if err := database.UpsertRadarRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	service := NewService(ServiceConfig{Repo: NewRepository(database.Conn())})
	if _, err := database.Conn().ExecContext(ctx, `
		CREATE TRIGGER reject_radar_status BEFORE UPDATE OF status ON radar_releases
		WHEN NEW.status='downloaded'
		BEGIN SELECT RAISE(FAIL, 'test status failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateRadarReleaseJob(ctx, release.ID, url); !errors.Is(err, errQueueStorage) {
		t.Fatalf("expected storage failure: %v", err)
	}
	count := func(query string, want int) {
		t.Helper()
		var got int
		if err := database.Conn().QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d: %v", query, got, want, err)
		}
	}
	count("SELECT count(*) FROM download_jobs", 0)
	count("SELECT count(*) FROM radar_download_receipts", 0)
	count("SELECT count(*) FROM radar_releases WHERE status='new'", 1)
	if _, err := database.Conn().ExecContext(ctx, "DROP TRIGGER reject_radar_status"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	const callers = 8
	ids := make(chan string, callers)
	errs := make(chan error, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job, err := service.CreateRadarReleaseJob(ctx, release.ID, url)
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
	var jobID string
	for id := range ids {
		if jobID != "" && jobID != id {
			t.Fatalf("duplicate job: %s != %s", jobID, id)
		}
		jobID = id
	}
	if jobID == "" {
		t.Fatal("no job created")
	}
	count("SELECT count(*) FROM download_jobs", 1)
	count("SELECT count(*) FROM radar_download_receipts", 1)
	count("SELECT count(*) FROM radar_releases WHERE status='downloaded'", 1)
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	database, err = db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	service = NewService(ServiceConfig{Repo: NewRepository(database.Conn())})
	replayed, err := service.CreateRadarReleaseJob(ctx, release.ID, url)
	if err != nil || replayed.ID != jobID {
		t.Fatalf("replay did not use original job: %+v %v", replayed, err)
	}
	if err := service.DeleteJob(ctx, jobID); err != nil {
		t.Fatal(err)
	}
	if err := database.SetRadarReleaseStatus(ctx, release.ID, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateRadarReleaseJob(ctx, release.ID, url); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("deleted job replay must conflict: %v", err)
	}
	count("SELECT count(*) FROM download_jobs", 0)
	count("SELECT count(*) FROM radar_download_receipts", 1)
	count("SELECT count(*) FROM radar_releases WHERE status='new'", 1)
}

func TestRadarDownloadRejectsStaleSourceAndUnavailableJob(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "radar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := t.Context()
	const url = "https://www.deezer.com/album/42"
	release := &db.RadarReleaseEntity{
		ArtistName: "Artist", Title: "Album", ReleaseType: "album",
		SourceURL: url, Status: "new", IsRadar: true,
	}
	if err := database.UpsertRadarRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	service := NewService(ServiceConfig{Repo: repo})
	if _, err := service.CreateRadarReleaseJob(ctx, release.ID, "https://www.deezer.com/album/43"); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("stale URL accepted: %v", err)
	}
	manual, err := service.CreateJob(ctx, url, "auto")
	if err != nil {
		t.Fatal(err)
	}
	radar, err := service.CreateRadarReleaseJob(ctx, release.ID, url)
	if err != nil || radar.ID != manual.ID {
		t.Fatalf("manual queue not reused: %+v %v", radar, err)
	}
	if err := repo.UpdateJobStatus(ctx, manual.ID, StatusCancelled, "cancelled", nil); err != nil {
		t.Fatal(err)
	}
	if err := database.SetRadarReleaseStatus(ctx, release.ID, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateRadarReleaseJob(ctx, release.ID, url); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("cancelled job incorrectly confirmed: %v", err)
	}
	got, err := database.GetRadarReleaseByID(ctx, release.ID)
	if err != nil || got.Status != "new" {
		t.Fatalf("wrong release status after conflict: %+v %v", got, err)
	}
}
