package downloader

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/db"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

// Exercise the actual organizer/scanner importer against a persisted queue.
// Seed the external catalog only; presence after import must be computed by
// the production index, not by an UPDATE in the test.
func TestBackfillReservationThroughRealImport(t *testing.T) {
	for _, status := range []JobStatus{StatusReady, StatusPartialReady} {
		t.Run(string(status), func(t *testing.T) {
			ctx := t.Context()
			env := testkit.NewEnv(t)
			conn := env.DB.Conn()
			index := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
			importer := organizer.NewService(env.MusicSandbox, env.TmpSandbox)
			importer.SetTrackChanger(index)
			repo := NewRepository(conn)
			svc := NewService(ServiceConfig{Repo: repo, TmpSandbox: env.TmpSandbox, MusicSandbox: env.MusicSandbox})
			defer svc.Close()

			tags := func(title string, number int) id3.TrackTags {
				return id3.TrackTags{Title: title, Artist: "Band", Album: "Live", AlbumArtist: "Band",
					TrackNumber: number, TrackTotal: 4, DiscNumber: 1, DiscTotal: 1, Year: 2026}
			}
			read := func(path string) []byte {
				t.Helper()
				data, err := safefs.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			resolve := func(sb *sandbox.PathSandbox, path string) string {
				t.Helper()
				full, err := sb.Resolve(path, false, sandbox.LiteralPath)
				if err != nil {
					t.Fatal(err)
				}
				return full
			}
			const folder = "Live"
			const existingRel = folder + "/01. Intro.mp3"
			existing, err := testkit.CreateDummyMP3WithTags(env.MusicSandbox, existingRel, tags("Intro", 1), nil)
			if err != nil {
				t.Fatal(err)
			}
			existingBefore := read(existing)
			if err := index.IndexFile(existing, existingRel); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(ctx, `UPDATE albums SET deezer_id='44', catalog_checked_at=CURRENT_TIMESTAMP WHERE folder_path='Live';
				INSERT INTO release_tracklist (album_id,title,artist_id,artist_credit,track_number,disc_number,deezer_id,is_present)
				SELECT id,'Intro',artist_id,'Band',1,1,'441',1 FROM albums WHERE folder_path='Live'
				UNION ALL SELECT id,'Middle',artist_id,'Band',2,1,'442',0 FROM albums WHERE folder_path='Live'
				UNION ALL SELECT id,'Outro',artist_id,'Band',3,1,'443',0 FROM albums WHERE folder_path='Live'
				UNION ALL SELECT id,'Bonus',artist_id,'Band',4,1,'444',0 FROM albums WHERE folder_path='Live'`); err != nil {
				t.Fatal(err)
			}
			first := db.BackfillSelection{TrackPosition: db.ReleasePosition(1, 2), DeezerID: "442"}
			second := db.BackfillSelection{TrackPosition: db.ReleasePosition(1, 3), DeezerID: "443"}
			remaining := db.BackfillSelection{TrackPosition: db.ReleasePosition(1, 4), DeezerID: "444"}
			target := folder
			job := &Job{ID: "original", Status: status, IsBackfill: true, TargetAlbumPath: &target,
				Backfill: &BackfillRequest{AlbumID: "44", Positions: []db.BackfillSelection{first, second}}}
			if err := repo.CreateJob(ctx, job); err != nil {
				t.Fatal(err)
			}
			svc.AddJob(job)
			create := func(selection db.BackfillSelection) (*Job, error) {
				return svc.CreateBackfillJob(ctx, folder, "Live", "Band", "44", nil, nil, selection)
			}
			assertReserved := func() {
				t.Helper()
				if _, err := create(remaining); !errors.Is(err, db.ErrCatalogAlbumChanged) {
					t.Fatalf("reservation bypass: %v", err)
				}
				saved, err := repo.GetJob(ctx, job.ID)
				if err != nil || saved == nil || saved.Status != status || saved.Backfill == nil ||
					len(saved.Backfill.Positions) != 2 || saved.Backfill.Positions[0] != first || saved.Backfill.Positions[1] != second {
					t.Fatalf("reservation lost: %+v, %v", saved, err)
				}
			}
			const firstRel = "original/converted/Middle%25%2F%2e.mp3"
			const secondRel = "original/converted/Outro.mp3"
			plain, err := testkit.CreateDummyMP3WithTags(env.TmpSandbox, "original/converted/plain.mp3", tags("Middle", 2), nil)
			if err != nil {
				t.Fatal(err)
			}
			stagedFirst := resolve(env.TmpSandbox, firstRel)
			if err := safefs.Rename(plain, stagedFirst); err != nil {
				t.Fatal(err)
			}
			stagedSecond, err := testkit.CreateDummyMP3WithTags(env.TmpSandbox, secondRel, tags("Outro", 3), nil)
			if err != nil {
				t.Fatal(err)
			}
			firstBefore, secondBefore := read(stagedFirst), read(stagedSecond)
			const lyricText = "[00:01.00]Middle"
			stagedLyrics := resolve(env.TmpSandbox, strings.TrimSuffix(firstRel, ".mp3")+".lrc")
			if err := safefs.WriteFile(stagedLyrics, []byte(lyricText), 0600); err != nil {
				t.Fatal(err)
			}
			firstTags, secondTags := tags("Middle", 2), tags("Outro", 3)
			firstTags.Path = "tmp_downloads/" + firstRel
			secondTags.Path = "tmp_downloads/" + secondRel
			missing := secondTags
			missing.Path = "tmp_downloads/original/converted/not-present.mp3"

			assertReserved()
			result, err := importer.MoveAlbumIntoContext(ctx, folder, "Live", "Band", []id3.TrackTags{firstTags, missing}, "")
			if err != nil || result == nil || result.Complete() || len(result.TrackResults) != 2 ||
				result.TrackResults[0].Status != "moved" || result.TrackResults[1].Status == "moved" {
				t.Fatalf("real partial import: %+v, %v", result, err)
			}
			assertImported := func(rel, title string, number int, before []byte) {
				t.Helper()
				full := resolve(env.MusicSandbox, rel)
				const audioBytes = 4 * testkit.MPEG1Layer3FrameSize
				after := read(full)
				if len(before) < audioBytes || len(after) < audioBytes || !bytes.Equal(before[len(before)-audioBytes:], after[len(after)-audioBytes:]) {
					t.Fatal("import changed MP3 audio frames")
				}
				got, err := id3.ReadTags(full, rel)
				if err != nil || got.Title != title || got.TrackNumber != number || got.Album != "Live" {
					t.Fatalf("imported tags: %+v, %v", got, err)
				}
				var present, indexed int
				if err := conn.QueryRowContext(ctx, `SELECT is_present FROM release_tracklist WHERE track_number=? AND disc_number=1`, number).Scan(&present); err != nil || present != 1 {
					t.Fatalf("real import did not reconcile catalog: present=%d err=%v", present, err)
				}
				if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM tracks WHERE file_path=? AND title=?`, rel, title).Scan(&indexed); err != nil || indexed != 1 {
					t.Fatalf("real import did not reconcile index: indexed=%d err=%v", indexed, err)
				}
			}
			firstDest := result.TrackResults[0].DestinationPath
			assertImported(firstDest, "Middle", 2, firstBefore)
			if got := read(resolve(env.MusicSandbox, strings.TrimSuffix(firstDest, filepath.Ext(firstDest))+".lrc")); string(got) != lyricText {
				t.Fatalf("import lost lyrics: %q", got)
			}
			for _, path := range []string{stagedFirst, stagedLyrics} {
				if _, err := safefs.Stat(path); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("import did not consume staging %s: %v", path, err)
				}
			}
			if !bytes.Equal(secondBefore, read(stagedSecond)) {
				t.Fatal("failed item changed pending MP3")
			}
			assertReserved()
			if finished, err := svc.FinishImport(ctx, job.ID); err != nil || finished {
				t.Fatalf("partial import was finalized: %v, %v", finished, err)
			}
			if _, err := svc.RetryJob(ctx, job.ID); err == nil {
				t.Fatal("retry accepted a job with remaining staged audio")
			}
			if n := svc.ClearCompletedJobs(ctx); n != 0 {
				t.Fatalf("bulk cleanup discarded partial import: %d", n)
			}

			result, err = importer.MoveAlbumIntoContext(ctx, folder, "Live", "Band", []id3.TrackTags{secondTags}, "")
			if err != nil || result == nil || !result.Complete() || len(result.TrackResults) != 1 {
				t.Fatalf("remaining real import: %+v, %v", result, err)
			}
			assertImported(result.TrackResults[0].DestinationPath, "Outro", 3, secondBefore)
			assertReserved()
			if _, err := conn.ExecContext(ctx, `CREATE TRIGGER reject_finish_import BEFORE DELETE ON download_jobs
				BEGIN SELECT RAISE(ABORT, 'finish import failure'); END`); err != nil {
				t.Fatal(err)
			}
			if finished, err := svc.FinishImport(ctx, job.ID); err == nil || finished {
				t.Fatalf("failed cleanup reported success: %v, %v", finished, err)
			}
			assertReserved()
			if _, err := conn.ExecContext(ctx, "DROP TRIGGER reject_finish_import"); err != nil {
				t.Fatal(err)
			}
			if finished, err := svc.FinishImport(ctx, job.ID); err != nil || !finished {
				t.Fatalf("finish after real import: %v, %v", finished, err)
			}
			if saved, err := repo.GetJob(ctx, job.ID); err != nil || saved != nil {
				t.Fatalf("finished reservation still persisted: %+v, %v", saved, err)
			}
			for _, selection := range []db.BackfillSelection{first, second} {
				if _, err := create(selection); !errors.Is(err, db.ErrCatalogAlbumChanged) {
					t.Fatalf("imported position could be queued again: %v", err)
				}
			}
			if _, err := create(remaining); err != nil {
				t.Fatalf("remaining catalog gap cannot be reserved: %v", err)
			}
			if !bytes.Equal(existingBefore, read(existing)) {
				t.Fatal("original library audio or tags were changed")
			}
			var pending int
			if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM library_index_pending").Scan(&pending); err != nil || pending != 0 {
				t.Fatalf("unreconciled index changes: %d, %v", pending, err)
			}
			var integrity string
			if err := conn.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
				t.Fatalf("SQLite integrity: %q, %v", integrity, err)
			}
		})
	}
}
