package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestCensorshipPathsFollowLibraryMove(t *testing.T) {
	ctx := t.Context()
	database, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	conn := database.Conn()
	mustReleaseSQL(t, conn, `
		INSERT INTO censorship_runs(id,options_json) VALUES('run','{}');
		INSERT INTO censorship_items(run_id,file_path,reference_path)
			VALUES ('run','song.mp3','ref.mp3'),('run','ref.mp3','song.mp3');
	`)
	move := func(from, to string, merged bool) {
		t.Helper()
		tx, err := conn.BeginTx(ctx, &sql.TxOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, _, err = PrepareLibraryTrackUpdate(ctx, tx, from, to, merged); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	move("song.mp3", "renamed.mp3", false)
	move("ref.mp3", "renamed reference.mp3", false)
	move("renamed.mp3", "another audio.mp3", true)
	if n := libraryRowCount(t, conn, `SELECT count(*) FROM censorship_items
		WHERE (file_path='song.mp3' AND reference_path='ref.mp3' AND current_file_path='renamed.mp3' AND current_reference_path='renamed reference.mp3')
		   OR (file_path='ref.mp3' AND reference_path='song.mp3' AND current_file_path='renamed reference.mp3' AND current_reference_path='renamed.mp3')`); n != 2 {
		t.Fatalf("recorded moves = %d, want 2", n)
	}
}
