package audit_test

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"music-manager/internal/features/audit"
)

func TestRepositoryPresentTrackNumbersReadErrors(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec("CREATE TABLE tracks(album_id INTEGER, track_number INTEGER); INSERT INTO tracks VALUES (1, NULL), (1, 2)"); err != nil {
		t.Fatal(err)
	}
	repo := audit.NewRepository(conn)
	ctx := context.Background()
	got, err := repo.GetPresentTrackNumbers(ctx, 1)
	if err != nil || !reflect.DeepEqual(got, []int{2}) {
		t.Fatalf("NULL and valid position: %v, %v", got, err)
	}
	got, err = repo.GetPresentTrackNumbers(ctx, 2)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty album: %v, %v", got, err)
	}
	if _, err := conn.Exec("INSERT INTO tracks VALUES (1, 'invalid')"); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.GetPresentTrackNumbers(ctx, 1); err == nil || got != nil {
		t.Fatalf("partial scan returned %v, %v", got, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := repo.GetPresentTrackNumbers(cancelled, 1); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("cancelled query returned %v, %v", got, err)
	}
}

func TestRepositoryInvalidPathsIterationError(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	// First row succeeds; SQLite fails when evaluating the second row.
	if _, err := conn.Exec("CREATE VIEW tracks AS SELECT 'good.mp3' AS file_path, NULL AS suggested_path, NULL AS path_violation_reason, 0 AS is_path_valid UNION ALL SELECT json_extract('invalid json', '$'), NULL, NULL, 0"); err != nil {
		t.Fatal(err)
	}
	repo := audit.NewRepository(conn)
	got, err := repo.GetInvalidPaths(context.Background())
	if err == nil || got != nil {
		t.Fatalf("iteration failure returned %v, %v", got, err)
	}
}
