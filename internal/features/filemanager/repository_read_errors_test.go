package filemanager_test

import (
	"net/http"
	"testing"

	"music-manager/internal/features/filemanager"
)

func TestMetadataCacheReadErrorReachesListing(t *testing.T) {
	env, _ := setupFileManagerEnv(t)
	repo := filemanager.NewRepository(env.DB.Conn())
	ctx := t.Context()
	cache, err := repo.GetTracksMetadataCache(ctx)
	if err != nil || len(cache) != 0 {
		t.Fatalf("empty cache: %v, %v", cache, err)
	}
	if _, err := env.DB.Conn().Exec(`
		INSERT INTO artists(id,name,clean_name) VALUES (11,'Ann','ann');
		INSERT INTO albums(id,artist_id,title,clean_title,folder_path) VALUES (21,11,'Album','album','Album');
		INSERT INTO tracks(album_id,artist_id,title,clean_title,file_path,file_size,mtime,duration)
		VALUES (21,11,'Good','good','Album/01.mp3',1,0,180),
		       (21,11,'Bad','bad','Album/02.mp3',1,0,'invalid duration');`); err != nil {
		t.Fatal(err)
	}
	cache, err = repo.GetTracksMetadataCache(ctx)
	if err == nil || cache != nil {
		t.Fatalf("partial metadata cache: %v, %v", cache, err)
	}
	for _, path := range []string{"/api/files", "/api/files?recursive=true"} {
		resp := env.Do(env.NewRequest(http.MethodGet, path, nil))
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("%s: got status %d, want 500", path, resp.StatusCode)
		}
	}
}
