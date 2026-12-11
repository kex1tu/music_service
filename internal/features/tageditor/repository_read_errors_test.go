package tageditor_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"music-manager/internal/features/tageditor"
	"music-manager/internal/testkit"
)

type genreFailureDB struct {
	*sql.DB
	err error
}

func (d genreFailureDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "JOIN track_genres") {
		return nil, d.err
	}
	return d.DB.QueryContext(ctx, query, args...)
}

func TestRepositoryGenreReadErrorPropagates(t *testing.T) {
	env := testkit.NewEnv(t)
	if _, err := env.DB.Conn().Exec(`
		INSERT INTO artists(id,name,clean_name) VALUES (11,'Ann','ann');
		INSERT INTO albums(id,artist_id,title,clean_title,folder_path) VALUES (21,11,'Album','album','Album');
		INSERT INTO tracks(id,album_id,artist_id,title,clean_title,file_path,file_size,mtime,bitrate)
		VALUES (31,21,11,'Song','song','Album/01.mp3',1,0,320);`); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	normal := tageditor.NewRepository(env.DB.Conn())
	if got, err := normal.GetTrackByPath(ctx, "Album/01.mp3"); err != nil || got == nil || len(got.Genres) != 0 {
		t.Fatalf("empty genres: %v, %v", got, err)
	}
	if got, err := normal.GetTrackByPath(ctx, "missing.mp3"); got != nil || !errors.Is(err, tageditor.ErrTrackNotFound) {
		t.Fatalf("missing track: %v, %v", got, err)
	}
	failure := errors.New("genre lookup failed")
	repo := tageditor.NewRepository(genreFailureDB{DB: env.DB.Conn(), err: failure})
	if got, err := repo.GetTrackByPath(ctx, "Album/01.mp3"); got != nil || !errors.Is(err, failure) {
		t.Fatalf("single track: %v, %v", got, err)
	}
	if got, err := repo.GetTracksByAlbumID(ctx, 21); got != nil || !errors.Is(err, failure) {
		t.Fatalf("album: %v, %v", got, err)
	}
	if got, err := repo.GetTracksByFolderPath(ctx, "Album"); got != nil || !errors.Is(err, failure) {
		t.Fatalf("folder: %v, %v", got, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := normal.GetTrackGenres(cancelled, 31); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled genres: %v, %v", got, err)
	}
}
