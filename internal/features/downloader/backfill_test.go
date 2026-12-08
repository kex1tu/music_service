package downloader

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/db"
	"music-manager/internal/services/resolver"
)

func TestBackfillKeepsSelectedDiscAndCatalogIDAfterReload(t *testing.T) {
	ctx := t.Context()
	database, err := db.Open(filepath.Join(t.TempDir(), "backfill.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Conn().ExecContext(ctx, `
		INSERT INTO artists (id, name, clean_name) VALUES (1, 'Band', 'band');
		INSERT INTO albums (id, artist_id, title, clean_title, folder_path) VALUES (1, 1, 'Live', 'live', 'Live');
		INSERT INTO release_tracklist (album_id, title, artist_id, artist_credit, track_number, disc_number, deezer_id)
		VALUES (1, 'Intro', 1, 'Band', 1, 1, '441'), (1, 'Intro', 1, 'Band', 1, 2, '442');
	`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	svc := &Service{repo: repo}
	selection := &BackfillRequest{AlbumID: "44", Positions: []db.BackfillSelection{{
		TrackPosition: db.ReleasePosition(2, 1), DeezerID: "442",
	}}}
	if err := svc.freezeBackfillSelection(ctx, "Live", selection); err != nil {
		t.Fatal(err)
	}
	folder := "Live"
	job := &Job{ID: "multidisc", Status: StatusQueued, IsBackfill: true, TargetAlbumPath: &folder, Backfill: selection}
	if err := repo.CreateJob(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatal(err)
	}
	list, err := repo.GetAllJobs(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("load jobs: %v, %v", list, err)
	}
	restored := list[0]
	if restored.Backfill == nil || len(restored.Backfill.Positions) != 1 || restored.Backfill.Positions[0] != selection.Positions[0] {
		t.Fatalf("selection did not survive persistence: %+v", restored.Backfill)
	}
	_, tracks, err := svc.resolveBackfill(ctx, restored)
	if err != nil || len(tracks) != 1 || tracks[0].DiscNumber != 2 || tracks[0].TrackNumber != 1 || tracks[0].TrackID != "dz_442" {
		t.Fatalf("resolved the wrong catalog position: %+v, %v", tracks, err)
	}

	ambiguous := &BackfillRequest{AlbumID: "44", TrackNumbers: []int{1}}
	if err := svc.freezeBackfillSelection(ctx, "Live", ambiguous); err == nil {
		t.Fatal("ambiguous legacy track number selected more than one disc")
	}
}

func TestManualReleaseBackfillPersistsOnlyItsCatalogPositions(t *testing.T) {
	ctx := t.Context()
	database, err := db.Open(filepath.Join(t.TempDir(), "backfill.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	music, err := sandbox.NewPathSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	svc := NewService(ServiceConfig{Repo: repo, MusicSandbox: music})
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Error(err)
		}
	})
	const source = "https://music.youtube.com/watch?v=fixture"
	result, err := svc.SwitchReleaseSource(ctx, SwitchReleaseSourceRequest{
		TargetPath: "CD edition", SourceURL: source, MissingOnly: true,
		TrackMapping: map[int]string{0: source},
		TargetTracks: []resolver.ResolvedTrack{{TrackID: "dz_442", TrackNumber: 1, DiscNumber: 2, Title: "Intro"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := repo.GetJob(ctx, result.JobID)
	want := db.BackfillSelection{TrackPosition: db.ReleasePosition(2, 1), DeezerID: "442"}
	if err != nil || job == nil || !job.IsBackfill || job.Backfill == nil || len(job.Backfill.Positions) != 1 ||
		job.Backfill.Positions[0] != want || job.TargetAlbumPath == nil || *job.TargetAlbumPath != "CD edition" {
		t.Fatalf("wrong persisted manual backfill: %+v, %v", job, err)
	}
	_, tracks, err := svc.resolveBackfill(ctx, job)
	if err != nil || len(tracks) != 1 || tracks[0].TrackID != "dz_442" ||
		tracks[0].DiscNumber != 2 || tracks[0].AudioSourceURL != source {
		t.Fatalf("wrong resolved manual backfill: %+v, %v", tracks, err)
	}

	// The position can be filled by another import while the job waits.
	_, err = database.Conn().ExecContext(ctx, `
		INSERT INTO artists (id, name, clean_name) VALUES (1, 'Band', 'band');
		INSERT INTO albums (id, artist_id, title, clean_title, folder_path, catalog_checked_at)
		VALUES (1, 1, 'Live', 'live', 'CD edition', CURRENT_TIMESTAMP);
		INSERT INTO release_tracklist (album_id, title, artist_id, artist_credit, track_number, disc_number, deezer_id, is_present)
		VALUES (1, 'Intro', 1, 'Band', 1, 2, '442', 1), (1, 'Intro', 1, 'Band', 1, 1, '441', 0);
	`)
	if err != nil {
		t.Fatal(err)
	}
	// Once verified, even the manual release-picker must reject a new
	// explicit selection for an already present catalog position.
	if _, err := svc.SwitchReleaseSource(ctx, SwitchReleaseSourceRequest{
		TargetPath: "CD edition", SourceURL: source, MissingOnly: true,
		TrackMapping: map[int]string{0: source},
		TargetTracks: []resolver.ResolvedTrack{{TrackID: "dz_442", TrackNumber: 1, DiscNumber: 2, Title: "Intro"}},
	}); !errors.Is(err, db.ErrCatalogAlbumChanged) {
		t.Fatalf("manual picker accepted a stale verified gap: %v", err)
	}
	_, tracks, err = svc.resolveBackfill(ctx, job)
	if err != nil || len(tracks) != 0 {
		t.Fatalf("selected position is now present: %+v, %v", tracks, err)
	}
	_, err = database.Conn().ExecContext(ctx, `UPDATE release_tracklist SET is_present = 0 WHERE disc_number = 2`)
	if err != nil {
		t.Fatal(err)
	}
	_, tracks, err = svc.resolveBackfill(ctx, job)
	if err != nil || len(tracks) != 1 || tracks[0].TrackID != "dz_442" || tracks[0].AudioSourceURL != source {
		t.Fatalf("confirmed gap lost its selected source: %+v, %v", tracks, err)
	}
}


func TestVerifiedBackfillQueueRejectsStaleAndConcurrentSelections(t *testing.T) {
	ctx := t.Context()
	database, err := db.Open(filepath.Join(t.TempDir(), "backfill.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, err = database.Conn().ExecContext(ctx, `
		INSERT INTO artists (id, name, clean_name) VALUES (1, 'Band', 'band');
		INSERT INTO albums (id, artist_id, title, clean_title, folder_path, deezer_id, catalog_checked_at)
		VALUES (1, 1, 'Live', 'live', 'Live', '44', CURRENT_TIMESTAMP);
		INSERT INTO release_tracklist (album_id, title, artist_id, artist_credit, track_number, disc_number, deezer_id, is_present)
		VALUES (1, 'Intro', 1, 'Band', 1, 1, '441', 1), (1, 'Outro', 1, 'Band', 1, 2, '442', 0);
	`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	svc := NewService(ServiceConfig{Repo: repo})
	t.Cleanup(func() { _ = svc.Close() })
	create := func(disc int, id string) (*Job, error) {
		return svc.CreateBackfillJob(ctx, "Live", "Live", "Band", "44", nil, nil,
			db.BackfillSelection{TrackPosition: db.ReleasePosition(disc, 1), DeezerID: id})
	}
	for _, stale := range []struct{ disc int; id string }{{1, "441"}, {2, "old"}} {
		if _, err := create(stale.disc, stale.id); !errors.Is(err, db.ErrCatalogAlbumChanged) {
			t.Fatalf("stale selection accepted: %+v %v", stale, err)
		}
	}
	// A move *out* of the release and a parent deletion both make
	// the catalog unreliable even though the target is outside Live.
	for _, intent := range []struct{ target, source string; kind int }{
		{"Other/01.mp3", "Live/01.mp3", 0},
		{"Live", "Live", 2},
	} {
		if _, err := database.Conn().ExecContext(ctx, "INSERT INTO library_index_pending (target_path,source_path,source_is_staging,merge_into_target,delete_kind) VALUES (?,?,?,?,?)", intent.target, intent.source, 0, 0, intent.kind); err != nil {
			t.Fatal(err)
		}
		if _, err := create(2, "442"); !errors.Is(err, db.ErrCatalogAlbumChanged) {
			t.Fatalf("pending index operation accepted: %+v %v", intent, err)
		}
		if _, err := database.Conn().ExecContext(ctx, "DELETE FROM library_index_pending"); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			_, err := create(2, "442")
			results <- err
		})
	}
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, db.ErrCatalogAlbumChanged) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	jobs, err := repo.GetAllJobs(ctx)
	if err != nil || success != 1 || conflicts != 1 || len(jobs) != 1 {
		t.Fatalf("queue: success=%d conflicts=%d jobs=%d err=%v", success, conflicts, len(jobs), err)
	}
	first := jobs[0]
	for _, status := range []JobStatus{StatusReady, StatusPartialReady} {
		if err := repo.UpdateJobStatus(ctx, first.ID, status, "", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := create(2, "442"); !errors.Is(err, db.ErrCatalogAlbumChanged) {
			t.Fatalf("unimported %s job did not reserve the release: %v", status, err)
		}
	}
	if err := repo.UpdateJobStatus(ctx, first.ID, StatusError, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := create(2, "442"); err != nil {
		t.Fatal(err)
	}
	first.Status = StatusQueued
	if err := repo.updateJobWithSelection(ctx, first, StatusError); !errors.Is(err, db.ErrCatalogAlbumChanged) {
		t.Fatalf("retry bypassed reservation: %v", err)
	}
}
