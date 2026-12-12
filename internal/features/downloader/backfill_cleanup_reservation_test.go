package downloader

import (
	"errors"
	"io/fs"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/db"
)

func TestBackfillReservationThroughReadyRetryAndCleanup(t *testing.T) {
	for _, status := range []JobStatus{StatusReady, StatusPartialReady} {
		t.Run(string(status), func(t *testing.T) {
			for _, action := range []string{"finish_import", "retry_cleanup"} {
				t.Run(action, func(t *testing.T) {
					ctx := t.Context()
					svc, repo, sb := cleanupFixture(t)
					if _, err := repo.db.ExecContext(ctx, `
						INSERT INTO artists (id, name, clean_name) VALUES (1, 'Band', 'band');
						INSERT INTO albums (id, artist_id, title, clean_title, folder_path, deezer_id, catalog_checked_at)
						VALUES (1, 1, 'Live', 'live', 'Live', '44', CURRENT_TIMESTAMP);
						INSERT INTO release_tracklist (album_id, title, artist_id, artist_credit, track_number, disc_number, deezer_id, is_present)
						VALUES (1, 'Intro', 1, 'Band', 1, 1, '441', 0), (1, 'Outro', 1, 'Band', 2, 1, '442', 0);
					`); err != nil {
						t.Fatal(err)
					}
					first := db.BackfillSelection{TrackPosition: db.ReleasePosition(1, 1), DeezerID: "441"}
					second := db.BackfillSelection{TrackPosition: db.ReleasePosition(1, 2), DeezerID: "442"}
					create := func(selection db.BackfillSelection) (*Job, error) {
						return svc.CreateBackfillJob(ctx, "Live", "Live", "Band", "44", nil, nil, selection)
					}
					folder := "Live"
					job := &Job{ID: "original", Status: status, IsBackfill: true, TargetAlbumPath: &folder,
						Backfill: &BackfillRequest{AlbumID: "44", Positions: []db.BackfillSelection{first}}}
					if err := repo.CreateJob(ctx, job); err != nil {
						t.Fatal(err)
					}
					svc.AddJob(job)
					audio := stageCleanupFile(t, sb, "original/converted/pending.mp3")
					lyrics := stageCleanupFile(t, sb, "original/converted/pending.lrc")

					assertReserved := func() {
						t.Helper()
						for _, selection := range []db.BackfillSelection{first, second} {
							if _, err := create(selection); !errors.Is(err, db.ErrCatalogAlbumChanged) {
								t.Fatalf("reservation bypass for %+v: %v", selection, err)
							}
						}
						jobs, err := repo.GetAllJobs(ctx)
						if err != nil || len(jobs) != 1 || jobs[0].ID != job.ID {
							t.Fatalf("duplicate persisted jobs: %+v, %v", jobs, err)
						}
					}
					assertReserved()
					if _, err := svc.RetryJob(ctx, job.ID); err == nil {
						t.Fatal("retry accepted a job with pending imports")
					}
					if finished, err := svc.FinishImport(ctx, job.ID); err != nil || finished {
						t.Fatalf("finish accepted pending imports: %v, %v", finished, err)
					}
					if n := svc.ClearCompletedJobs(ctx); n != 0 {
						t.Fatalf("bulk clear discarded pending import: %d", n)
					}
					for _, file := range []string{audio, lyrics} {
						if got, err := safefs.ReadFile(file); err != nil || string(got) != "keep" {
							t.Fatalf("staging changed: %q, %v", got, err)
						}
					}
					if err := safefs.Remove(audio); err != nil {
						t.Fatal(err)
					}
					// A sidecar alone still prevents import completion and retry.
					if finished, err := svc.FinishImport(ctx, job.ID); err != nil || finished {
						t.Fatalf("finish ignored pending sidecar: %v, %v", finished, err)
					}
					if _, err := svc.RetryJob(ctx, job.ID); err == nil {
						t.Fatal("retry ignored pending sidecar")
					}
					if err := safefs.Remove(lyrics); err != nil {
						t.Fatal(err)
					}

					switch action {
					case "finish_import":
						// Model the catalog update made by the importer. This test
						// exercises queue admission, not the import file writer.
						if _, err := repo.db.ExecContext(ctx, "UPDATE release_tracklist SET is_present=1 WHERE deezer_id='441'"); err != nil {
							t.Fatal(err)
						}
						if finished, err := svc.FinishImport(ctx, job.ID); err != nil || !finished {
							t.Fatalf("finish after import: %v, %v", finished, err)
						}
						if old, err := repo.GetJob(ctx, job.ID); err != nil || old != nil {
							t.Fatalf("finished job still persisted: %+v, %v", old, err)
						}
						if _, err := create(first); !errors.Is(err, db.ErrCatalogAlbumChanged) {
							t.Fatalf("imported position was queued again: %v", err)
						}
						if _, err := create(second); err != nil {
							t.Fatalf("remaining missing position cannot be queued: %v", err)
						}
					case "retry_cleanup":
						raw := stageCleanupFile(t, sb, "original/raw/partial.dat")
						// Fail the final SQLite transition, after filesystem cleanup,
						// without relying on process UID or filesystem permissions.
						if _, err := repo.db.ExecContext(ctx, `CREATE TRIGGER fail_backfill_retry
							BEFORE UPDATE OF status ON download_jobs
							WHEN OLD.status='CLEANUP_RETRY' AND NEW.status='QUEUED'
							BEGIN SELECT RAISE(ABORT, 'retry publication failed'); END`); err != nil {
							t.Fatal(err)
						}
						if _, err := svc.RetryJob(ctx, job.ID); err == nil {
							t.Fatal("failed cleanup publication reported success")
						}
						if _, err := safefs.Stat(raw); !errors.Is(err, fs.ErrNotExist) {
							t.Fatalf("raw cleanup did not run: %v", err)
						}
						saved, err := repo.GetJob(ctx, job.ID)
						if err != nil || saved == nil || saved.CleanupPending != cleanupRetry {
							t.Fatalf("cleanup intent not durable: %+v, %v", saved, err)
						}
						assertReserved()
						if claimed, err := repo.ClaimNextJob(ctx); err != nil || claimed != nil {
							t.Fatalf("worker claimed pending cleanup: %+v, %v", claimed, err)
						}
						if _, err := repo.db.ExecContext(ctx, "DROP TRIGGER fail_backfill_retry"); err != nil {
							t.Fatal(err)
						}
						svc.retryPendingCleanups(ctx)
						saved, err = repo.GetJob(ctx, job.ID)
						if err != nil || saved == nil || saved.Status != StatusQueued || saved.CleanupPending != "" ||
							saved.Backfill == nil || len(saved.Backfill.Positions) != 1 || saved.Backfill.Positions[0] != first {
							t.Fatalf("retry lost reservation/selection: %+v, %v", saved, err)
						}
						assertReserved()
						if err := svc.DeleteJob(ctx, job.ID); err != nil {
							t.Fatal(err)
						}
						if _, err := create(second); err != nil {
							t.Fatalf("explicit cleanup did not release reservation: %v", err)
						}
					}
				})
			}
		})
	}
}
