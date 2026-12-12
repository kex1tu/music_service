package downloader

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"music-manager/internal/db"
	"music-manager/internal/testkit"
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

func TestRadarDownloadSourceChangeAndConfirmedReplay(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "radar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := t.Context()
	const a = "https://www.deezer.com/album/42"
	const b = "https://www.deezer.com/album/43"
	release := &db.RadarReleaseEntity{ArtistName: "Artist", Title: "Album", ReleaseType: "album", SourceURL: a, Status: "new", IsRadar: true}
	if err := database.UpsertRadarRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	service := NewService(ServiceConfig{Repo: repo})
	first, err := service.CreateRadarReleaseJob(ctx, release.ID, a)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := service.CreateJob(ctx, a, "auto")
	if err != nil || ordinary.ID != first.ID {
		t.Fatalf("ordinary request duplicated active radar job: %+v %v", ordinary, err)
	}
	batch, added, err := service.CreateBatchJobsWithCount(ctx, []string{a, a}, "auto")
	if err != nil || added != 0 || len(batch) != 2 || batch[0].ID != first.ID || batch[1].ID != first.ID {
		t.Fatalf("batch duplicated active radar job: %+v %d %v", batch, added, err)
	}
	if _, err := database.Conn().ExecContext(ctx, "UPDATE radar_releases SET source_url=?,status='new',is_radar=1 WHERE id=?", b, release.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateRadarReleaseJob(ctx, release.ID, b); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("stale receipt accepted: %v", err)
	}
	if _, err := service.RetryRadarReleaseJob(ctx, release.ID, b, first.ID); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("active mismatched previous job replaced: %v", err)
	}
	if err := service.DeleteJob(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := service.RetryRadarReleaseJob(ctx, release.ID, b, first.ID)
	if err != nil || second.ID == first.ID {
		t.Fatalf("confirmed retry failed: %+v %v", second, err)
	}
	restarted := NewService(ServiceConfig{Repo: repo})
	again, err := restarted.RetryRadarReleaseJob(ctx, release.ID, b, first.ID)
	if err != nil || again.ID != second.ID {
		t.Fatalf("confirmed retry duplicated on replay: %+v %v", again, err)
	}
	if err := restarted.DeleteJob(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := database.SetRadarReleaseStatus(ctx, release.ID, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.RetryRadarReleaseJob(ctx, release.ID, b, first.ID); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("old confirmation created another job: %v", err)
	}
	third, err := restarted.RetryRadarReleaseJob(ctx, release.ID, b, second.ID)
	if err != nil || third.ID == second.ID {
		t.Fatalf("fresh confirmation failed: %+v %v", third, err)
	}
	if _, err := restarted.RetryRadarReleaseJob(ctx, release.ID, b, first.ID); !errors.Is(err, errRadarDownloadConflict) {
		t.Fatalf("stale confirmation accepted after next retry: %v", err)
	}
}

func TestRadarOrdinaryRepeatAfterTerminalJob(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "radar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := t.Context()
	const url = "https://www.deezer.com/album/42"
	release := &db.RadarReleaseEntity{ArtistName: "Artist", Title: "Album", ReleaseType: "album", SourceURL: url, Status: "new", IsRadar: true}
	if err := database.UpsertRadarRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	service := NewService(ServiceConfig{Repo: repo})
	first, err := service.CreateRadarReleaseJob(ctx, release.ID, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateJobStatus(ctx, first.ID, StatusReady, "ready", nil); err != nil {
		t.Fatal(err)
	}
	restarted := NewService(ServiceConfig{Repo: repo})
	ordinary, err := restarted.CreateJob(ctx, url, "auto")
	if err != nil || ordinary.ID == first.ID {
		t.Fatalf("ordinary terminal retry blocked: %+v %v", ordinary, err)
	}
	retry, err := restarted.RetryRadarReleaseJob(ctx, release.ID, url, first.ID)
	if err != nil || retry.ID != ordinary.ID {
		t.Fatalf("confirmed retry did not adopt new active ordinary job: %+v %v", retry, err)
	}
}

func TestRadarDownloadMergedReceiptDoesNotCreateAnotherJob(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "radar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := t.Context()
	const url = "https://www.deezer.com/album/55"
	// A group-only placeholder with a downloadable URL models the conditional
	// merge risk even if current catalogue providers rarely produce this state.
	edition := &db.RadarReleaseEntity{ArtistName: "Artist", Title: "Edition", DeezerID: "55", SourceURL: url, Status: "new"}
	group := &db.RadarReleaseEntity{ArtistName: "Artist", Title: "Group", MusicBrainzID: "group", SourceURL: url, Status: "new"}
	for _, release := range []*db.RadarReleaseEntity{edition, group} {
		if err := database.UpsertRadarRelease(ctx, release); err != nil {
			t.Fatal(err)
		}
	}
	service := NewService(ServiceConfig{Repo: NewRepository(database.Conn())})
	job, err := service.CreateRadarReleaseJob(ctx, group.ID, url)
	if err != nil {
		t.Fatal(err)
	}
	edition.MusicBrainzID = "group"
	if err := database.UpsertRadarRelease(ctx, edition); err != nil {
		t.Fatal(err)
	}
	if err := database.SetRadarReleaseStatus(ctx, edition.ID, "new"); err != nil {
		t.Fatal(err)
	}
	replay, err := service.CreateRadarReleaseJob(ctx, edition.ID, url)
	if err != nil || replay.ID != job.ID {
		t.Fatalf("merged receipt was lost: %+v %v", replay, err)
	}
}


func TestRadarReleaseJobForOwnerPersistsOwner(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := t.Context()
	const url = "https://www.deezer.com/album/420"
	release := &db.RadarReleaseEntity{
		ArtistName: "Artist", Title: "Owned album", ReleaseType: "album",
		SourceURL: url, Status: "new", IsRadar: true,
	}
	if err := env.DB.UpsertRadarRelease(ctx, release); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(env.DB.Conn())
	service := NewService(ServiceConfig{Repo: repo})
	job, err := service.CreateRadarReleaseJobForOwner(ctx, release.ID, url, env.AdminUserID)
	if err != nil {
		t.Fatal(err)
	}
	restarted := NewService(ServiceConfig{Repo: repo})
	persisted, ok := restarted.GetJob(job.ID)
	if !ok || persisted.OwnerUserID != env.AdminUserID {
		t.Fatalf("Radar job owner was not persisted: %+v", persisted)
	}
}
