package downloader

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/db"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/scanner"
)

// A move out of an album invalidates its catalog even though the pending
// target belongs to a different album. Exercise the real scanner journal
// and queue transaction, not a manually inserted pending row.
func TestBackfillReservationRejectsInFlightScannerSourceMove(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	database, err := db.Open(filepath.Join(t.TempDir(), "backfill.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	music, err := sandbox.NewPathSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	index := scanner.NewScanner(music, database, nil)
	writeTrack := func(rel, title string, number int) string {
		t.Helper()
		full, err := music.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("synthetic audio fixture"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := id3.WriteTags(full, id3.TrackTags{
			Title: title, Artist: "Band", Album: "Live", Genre: "Rock", TrackNumber: number,
		}, nil); err != nil {
			t.Fatal(err)
		}
		if err := index.IndexFile(full, rel); err != nil {
			t.Fatal(err)
		}
		return full
	}
	const sourceRel = "Live/01.mp3"
	const targetRel = "Other/01.mp3"
	source := writeTrack(sourceRel, "Intro", 1)
	writeTrack("Live/02.mp3", "Middle", 2)
	target, err := music.Resolve(targetRel, false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	conn := database.Conn()
	if _, err := conn.ExecContext(ctx, `UPDATE albums SET deezer_id='44', catalog_checked_at=CURRENT_TIMESTAMP WHERE folder_path='Live'`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO release_tracklist
		(album_id, title, artist_id, artist_credit, track_number, disc_number, deezer_id, is_present)
		SELECT id, 'Intro', artist_id, 'Band', 1, 1, '441', 1 FROM albums WHERE folder_path='Live'
		UNION ALL SELECT id, 'Middle', artist_id, 'Band', 2, 1, '442', 1 FROM albums WHERE folder_path='Live'
		UNION ALL SELECT id, 'Outro', artist_id, 'Band', 3, 1, '443', 0 FROM albums WHERE folder_path='Live'`); err != nil {
		t.Fatal(err)
	}
	var trackID int64
	if err := conn.QueryRowContext(ctx, "SELECT id FROM tracks WHERE file_path=?", sourceRel).Scan(&trackID); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(conn)
	newJob := func(id string) *Job {
		folder := "Live"
		return &Job{ID: id, Status: StatusQueued, IsBackfill: true, TargetAlbumPath: &folder,
			Backfill: &BackfillRequest{AlbumID: "44", Positions: []db.BackfillSelection{
				{TrackPosition: db.ReleasePosition(1, 3), DeezerID: "443"},
			}},
		}
	}
	// Positive control: the same position is valid before the move.
	if err := repo.CreateJob(ctx, newJob("before")); err != nil {
		t.Fatalf("valid reservation before move: %v", err)
	}
	if err := repo.DeleteJob(ctx, "before"); err != nil {
		t.Fatal(err)
	}

	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var moved string
	var moveErr error
	go func() {
		defer close(done)
		moved, moveErr = organizer.MoveIndexedTrack(ctx, index, source, target, false, func(actual string) error {
			if actual != target {
				return errors.New("unexpected move destination")
			}
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	// Always unblock and join the scanner before closing the temporary DB.
	defer func() {
		cancel()
		<-done
	}()
	select {
	case <-entered:
	case <-done:
		t.Fatalf("move exited before journal barrier: %v", moveErr)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source should already have moved: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("target should exist before reconciliation: %v", err)
	}
	var pending int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM library_index_pending
		WHERE source_path=? AND target_path=? AND source_is_staging=0`, sourceRel, targetRel).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("scanner journal: count=%d err=%v", pending, err)
	}
	if err := repo.CreateJob(ctx, newJob("during")); !errors.Is(err, db.ErrCatalogAlbumChanged) {
		t.Fatalf("reservation crossed pending source move: %v", err)
	}
	if jobs, err := repo.GetAllJobs(ctx); err != nil || len(jobs) != 0 {
		t.Fatalf("rejected reservation left jobs: %d, %v", len(jobs), err)
	}
	close(release)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if moveErr != nil || moved != target {
		t.Fatalf("move failed: %q, %v", moved, moveErr)
	}
	var currentID int64
	if err := conn.QueryRowContext(ctx, "SELECT id FROM tracks WHERE file_path=?", targetRel).Scan(&currentID); err != nil || currentID != trackID {
		t.Fatalf("track identity after move: %d, want %d, err=%v", currentID, trackID, err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM library_index_pending").Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("reconciliation left pending intents: %d, %v", pending, err)
	}
	// The still-missing third position can be queued once the index is stable.
	if err := repo.CreateJob(ctx, newJob("after")); err != nil {
		t.Fatalf("reservation did not recover after reconciliation: %v", err)
	}
}

// A directory deletion of an ancestor must invalidate a nested album's
// otherwise valid reservation even before the filesystem change begins.
func TestBackfillReservationRejectsPendingAncestorDeletion(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	database, err := db.Open(filepath.Join(t.TempDir(), "backfill.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	music, err := sandbox.NewPathSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	index := scanner.NewScanner(music, database, nil)
	const folder = "Artist/Live"
	const rel = folder + "/01.mp3"
	full, err := music.Resolve(rel, false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("synthetic audio fixture"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := id3.WriteTags(full, id3.TrackTags{Title: "Intro", Artist: "Band", Album: "Live", TrackNumber: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if err := index.IndexFile(full, rel); err != nil {
		t.Fatal(err)
	}
	conn := database.Conn()
	if _, err := conn.ExecContext(ctx, `UPDATE albums SET deezer_id='44', catalog_checked_at=CURRENT_TIMESTAMP WHERE folder_path=?`, folder); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO release_tracklist
		(album_id, title, artist_id, artist_credit, track_number, disc_number, deezer_id, is_present)
		SELECT id, 'Intro', artist_id, 'Band', 1, 1, '441', 1 FROM albums WHERE folder_path=?
		UNION ALL SELECT id, 'Outro', artist_id, 'Band', 2, 1, '442', 0 FROM albums WHERE folder_path=?`, folder, folder); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(conn)
	newJob := func(id string) *Job {
		p := folder
		return &Job{ID: id, Status: StatusQueued, IsBackfill: true, TargetAlbumPath: &p,
			Backfill: &BackfillRequest{AlbumID: "44", Positions: []db.BackfillSelection{
				{TrackPosition: db.ReleasePosition(1, 2), DeezerID: "442"},
			}},
		}
	}
	if err := repo.CreateJob(ctx, newJob("before")); err != nil {
		t.Fatalf("valid reservation before deletion: %v", err)
	}
	if err := repo.DeleteJob(ctx, "before"); err != nil {
		t.Fatal(err)
	}
	ancestor, err := music.Resolve("Artist", false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	// The filesystem refuses this deletion. The real scanner journal must
	// nevertheless block admission while the deletion is in flight.
	removeErr := errors.New("injected removal failure")
	var deleteErr error
	go func() {
		defer close(done)
		_, deleteErr = index.DeletePath(ctx, ancestor, true, func() error {
			close(entered)
			select {
			case <-release:
				return removeErr
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	defer func() {
		cancel()
		<-done
	}()
	select {
	case <-entered:
	case <-done:
		t.Fatalf("delete exited before journal barrier: %v", deleteErr)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var pending int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM library_index_pending WHERE target_path='Artist' AND delete_kind=2`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("ancestor deletion intent: %d, %v", pending, err)
	}
	if err := repo.CreateJob(ctx, newJob("during")); !errors.Is(err, db.ErrCatalogAlbumChanged) {
		t.Fatalf("reservation crossed ancestor deletion: %v", err)
	}
	if jobs, err := repo.GetAllJobs(ctx); err != nil || len(jobs) != 0 {
		t.Fatalf("rejected reservation left jobs: %d, %v", len(jobs), err)
	}
	close(release)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if !errors.Is(deleteErr, removeErr) {
		t.Fatalf("expected removal failure, got %v", deleteErr)
	}
	if _, err := os.Stat(full); err != nil {
		t.Fatalf("existing audio disappeared: %v", err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM library_index_pending").Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("failed deletion left pending intents: %d, %v", pending, err)
	}
	if err := repo.CreateJob(ctx, newJob("after")); err != nil {
		t.Fatalf("reservation did not recover after failed deletion: %v", err)
	}
}
