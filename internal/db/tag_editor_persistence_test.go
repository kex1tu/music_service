package db_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"music-manager/internal/db"
	"music-manager/internal/testkit"
)

func TestLibraryArtistAlbumConcurrentCreation(t *testing.T) {
	env := testkit.NewEnv(t)

	const numRoutines = 20
	var wg sync.WaitGroup

	artistName := "Concurrent Mastermind"
	albumTitle := "Parallel Symphony"

	for i := 0; i < numRoutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			artID, err := db.GetOrCreateLibraryArtist(ctx, env.DB.Conn(), artistName)
			if err != nil {
				t.Errorf("GetOrCreateArtist failed: %v", err)
				return
			}
			if artID <= 0 {
				t.Errorf("invalid artist ID: %d", artID)
				return
			}

			albID, err := db.UpsertLocalAlbum(ctx, env.DB.Conn(), albumTitle, artID, artistName, 2026, "Parallel Symphony", false)
			if err != nil {
				t.Errorf("GetOrCreateAlbum failed: %v", err)
				return
			}
			if albID <= 0 {
				t.Errorf("invalid album ID: %d", albID)
				return
			}
		}()
	}

	wg.Wait()

	// Verify exactly one artist and one album were created
	var artistCount, albumCount int
	_ = env.DB.Conn().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM artists WHERE name = ?", artistName).Scan(&artistCount)
	_ = env.DB.Conn().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM albums WHERE title = ?", albumTitle).Scan(&albumCount)

	if artistCount != 1 {
		t.Errorf("expected exactly 1 artist row, found %d", artistCount)
	}
	if albumCount != 1 {
		t.Errorf("expected exactly 1 album row, found %d", albumCount)
	}
}

func TestLibraryArtistCreationRollback(t *testing.T) {
	env := testkit.NewEnv(t)

	ctx := context.Background()

	tx, err := env.DB.Conn().BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("failed to begin tx: %v", err)
	}

	artistID, err := db.GetOrCreateLibraryArtist(ctx, tx, "Rollback Artist")
	if err != nil {
		t.Fatalf("tx GetOrCreateArtist failed: %v", err)
	}
	if artistID <= 0 {
		t.Fatalf("invalid artistID: %d", artistID)
	}

	// Rollback transaction
	_ = tx.Rollback()

	// Check that artist does NOT exist in the main database
	var count int
	_ = env.DB.Conn().QueryRowContext(ctx, "SELECT COUNT(*) FROM artists WHERE name = 'Rollback Artist'").Scan(&count)
	if count != 0 {
		t.Errorf("expected 0 artists after rollback, found %d", count)
	}
}
