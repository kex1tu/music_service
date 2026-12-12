package downloader

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	"music-manager/internal/services/resolver"
	"music-manager/internal/testkit"
)

func TestFilterMissingTracks(t *testing.T) {
	isrc := "USAAA0000001"
	tracks := []resolver.ResolvedTrack{{Title: "existing", Artist: "Artist", ISRC: &isrc}, {Title: "missing 1"}, {Title: "missing 2"}, {Title: "missing 3"}}
	failure := errors.New("lookup failed")
	for _, tc := range []struct {
		name      string
		failAt    int
		cancelAt  int
		wantErr   error
		wantCalls int
	}{
		{"mixed", 0, 0, nil, 4},
		{"first error", 1, 0, failure, 1},
		{"middle error", 3, 0, failure, 3},
		{"cancel during last lookup", 0, 4, context.Canceled, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			got, err := filterMissingTracks(ctx, tracks, func(_ context.Context, title, artist string, recording ...*string) (*ExistingTrackInfo, error) {
				if title != tracks[calls].Title || artist != tracks[calls].Artist || len(recording) != 1 || recording[0] != tracks[calls].ISRC {
					t.Fatal("lookup arguments or order changed")
				}
				calls++
				if calls == tc.cancelAt {
					cancel()
				}
				if calls == tc.failAt {
					return nil, failure
				}
				if title == "existing" {
					return &ExistingTrackInfo{}, nil
				}
				return nil, nil
			})
			if calls != tc.wantCalls || !errors.Is(err, tc.wantErr) {
				t.Fatalf("calls=%d err=%v; want %d/%v", calls, err, tc.wantCalls, tc.wantErr)
			}
			if tc.wantErr != nil {
				if got != nil {
					t.Fatal("partial result returned on failure")
				}
			} else if !reflect.DeepEqual(got, tracks[1:]) {
				t.Fatalf("unexpected selection: %+v", got)
			}
			if tracks[0].Title != "existing" || tracks[1].Title != "missing 1" || tracks[2].Title != "missing 2" || tracks[3].Title != "missing 3" {
				t.Fatal("source selection mutated")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := filterMissingTracks(ctx, tracks, func(context.Context, string, string, ...*string) (*ExistingTrackInfo, error) {
		t.Fatal("lookup called after cancellation")
		return nil, nil
	})
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestExecuteRegularSkipExistingDatabaseError(t *testing.T) {
	// An actual SQLite database with no library schema makes the lookup fail.
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	service := NewService(ServiceConfig{Repo: NewRepository(conn)})
	job := &Job{ID: "skip-existing-error", SkipExisting: true, SelectedTrackIndices: []int{0}, Tracks: []resolver.ResolvedTrack{{Title: "Track", Artist: "Artist"}}}
	// No resolver or sandbox is needed: the failed check must stop execution before either is used.
	service.executeRegular(context.Background(), job)
	snap := job.Snapshot()
	if snap.Status != StatusError || snap.Error == nil || !strings.Contains(*snap.Error, "Ошибка проверки медиатеки") || snap.CompletedTracks != 0 {
		t.Fatalf("unexpected failed job: %+v", snap)
	}
	if len(snap.Tracks) != 1 || snap.Tracks[0].Title != "Track" {
		t.Fatal("job selection was changed")
	}
}

func TestSkipExistingRealLibrary(t *testing.T) {
	env := testkit.NewEnv(t)
	if _, err := env.DB.Conn().Exec(`
		INSERT INTO artists(id,name,clean_name) VALUES (11,'Ann','ann');
		INSERT INTO albums(id,artist_id,title,clean_title,folder_path) VALUES (21,11,'Album','album','Album');
		INSERT INTO tracks(album_id, artist_id, title, clean_title, file_path, file_size, mtime, isrc)
		VALUES (21,11,'A-B','a b','Album/01.mp3',1,0,'USAAA0000001');`); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(env.DB.Conn())
	service := NewService(ServiceConfig{Repo: repo})
	existing := resolver.ResolvedTrack{Title: "A-B", Artist: "Ann"}
	missing := resolver.ResolvedTrack{Title: "New", Artist: "Ann"}
	got, err := filterMissingTracks(context.Background(), []resolver.ResolvedTrack{existing, missing}, repo.CheckTrackInLibrary)
	if err != nil || !reflect.DeepEqual(got, []resolver.ResolvedTrack{missing}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	job := &Job{ID: "skip-all-existing", SkipExisting: true, SelectedTrackIndices: []int{0}, Tracks: []resolver.ResolvedTrack{existing}}
	service.executeRegular(context.Background(), job)
	if snap := job.Snapshot(); snap.Status != StatusReady || snap.CompletedTracks != 0 || snap.TotalTracks != 0 {
		t.Fatalf("unexpected skipped job: %+v", snap)
	}
}

// A missing library schema must not affect a frozen selection when skipping is disabled.
// A missing audio source stops the pipeline locally at WAITING_SOURCE, without network I/O.
func TestExecuteRegularSkipExistingDisabled(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	service := NewService(ServiceConfig{Repo: NewRepository(conn)})
	job := &Job{ID: "skip-disabled", SkipExisting: false, SelectedTrackIndices: []int{0}, Tracks: []resolver.ResolvedTrack{{Title: "Track", Artist: "Artist"}}}
	service.executeRegular(context.Background(), job)
	if snap := job.Snapshot(); snap.Status != StatusWaitingSource || len(snap.Tracks) != 1 || snap.Tracks[0].Status != "waiting_source" {
		t.Fatalf("unexpected job after bypassing library lookup: %+v", snap)
	}
}
