package filemanager

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/features/downloader"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

func TestRedownloadQueueFailurePreservesOriginal(t *testing.T) {
	env := testkit.NewEnv(t)
	path := env.CreateDummyMP3("track.mp3", "Original", "Artist", "Album")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Conn().Exec(`CREATE TRIGGER fail_enqueue BEFORE INSERT ON download_jobs BEGIN SELECT RAISE(ABORT, 'queue unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	queue := downloader.NewService(downloader.ServiceConfig{Repo: downloader.NewRepository(env.DB.Conn())})
	t.Cleanup(func() { _ = queue.Close() })
	svc := NewService(ServiceConfig{MusicSandbox: env.MusicSandbox, RedownloadQueue: queue})
	if _, err := svc.Redownload(context.Background(), RedownloadRequest{Path: "track.mp3", Type: "track", DeleteExisting: true}); err == nil {
		t.Fatal("expected queue failure")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != string(original) {
		t.Fatalf("lost original: %q %v", b, err)
	}
}
func TestDeleteAllRootAliasesDenied(t *testing.T) {
	root := t.TempDir()
	sb, err := sandbox.NewPathSandbox(root)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(ServiceConfig{MusicSandbox: sb})
	for _, path := range []string{".", "./", "a/..", "%2e", "%2e%2f", "/", ""} {
		if _, err := svc.DeleteFile(context.Background(), path); err == nil {
			t.Errorf("accepted root alias %q", path)
		}
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root removed: %v", err)
	}
}

func TestDeleteDirectoryUsesLiteralPathAcrossDiskAndIndex(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := context.Background()
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		Repo:         NewRepository(env.DB.Conn()),
		LibraryIndex: index,
	})

	for _, dir := range []string{"A_B", "AxB", "a_b", "A%20B", "A B"} {
		path := filepath.Join(dir, "track.mp3")
		full, err := env.MusicSandbox.Resolve(path, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("audio fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if count, err := index.ScanAll(ctx); count != 5 || err != nil {
		t.Fatalf("initial scan: count=%d err=%v", count, err)
	}
	for _, dir := range []string{"A_B", "A%20B"} {
		result, err := svc.DeleteFile(ctx, dir)
		if err != nil || result.DeletedTracks != 1 {
			t.Fatalf("delete %s: %+v, %v", dir, result, err)
		}
	}
	for _, dir := range []string{"AxB", "a_b", "A B"} {
		path := filepath.Join(dir, "track.mp3")
		if _, err := os.Stat(filepath.Join(env.MusicSandbox.Root(), path)); err != nil {
			t.Fatalf("%s was removed from disk: %v", path, err)
		}
		var count int
		if err := env.DB.Conn().QueryRow("SELECT count(*) FROM tracks WHERE file_path = ?", path).Scan(&count); err != nil || count != 1 {
			t.Fatalf("%s was removed from the index: count=%d err=%v", path, count, err)
		}
	}
}

func TestTrackIDFollowsAnIndexedMoveAfterOldPathIsReused(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := context.Background()
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		Repo:         NewRepository(env.DB.Conn()),
	})
	const source, target = "Album/original.mp3", "Album/renamed.mp3"
	fullSource := env.CreateDummyMP3(source, "Original", "Artist", "Album")
	if err := index.IndexFile(fullSource, source); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := env.DB.Conn().QueryRow("SELECT id FROM tracks WHERE file_path = ?", source).Scan(&id); err != nil {
		t.Fatal(err)
	}
	svc.trackCache.Store(id, source)
	fullTarget, err := env.MusicSandbox.Resolve(target, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := index.ChangeTrack(ctx, fullSource, fullTarget, false, func() error {
		return os.Rename(fullSource, fullTarget)
	}); err != nil {
		t.Fatal(err)
	}
	env.CreateDummyMP3(source, "Another track", "Artist", "Album")

	_, path, _, _, err := svc.ResolveTrack(ctx, id)
	if err != nil || path != target {
		t.Fatalf("track ID resolved to %q, expected %q: %v", path, target, err)
	}
}

func TestRedownloadSourceBelongsToFile(t *testing.T) {
	env := testkit.NewEnv(t)
	conn := env.DB.Conn()
	_, err := conn.ExecContext(t.Context(), `
		INSERT INTO artists(id, name, clean_name) VALUES (1,'Original','original');
		INSERT INTO albums(id, title, clean_title, artist_id, folder_path) VALUES (1,'Album','album',1,'album');
		INSERT INTO tracks(album_id,artist_id,title,clean_title,file_path,file_size,mtime)
			VALUES (1,1,'Song','song','album/Song.mp3',10,0);
		UPDATE tracks SET source_url='https://youtu.be/pinned' WHERE file_path='album/Song.mp3';
		UPDATE artists SET name='Renamed', clean_name='renamed' WHERE id=1;
	`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(conn)
	artist, _, _, _, pin, _, _, err := repo.GetTrackDetailsForRedownload(t.Context(), "album/Song.mp3")
	if err != nil || artist != "Renamed" || pin != "https://youtu.be/pinned" {
		t.Fatalf("renamed artist=%q pin=%q err=%v", artist, pin, err)
	}
	_, err = conn.ExecContext(t.Context(), `
		INSERT INTO tracks(album_id,artist_id,title,clean_title,file_path,file_size,mtime)
			VALUES (1,1,'Song','song','album/Other Song.mp3',10,0);
	`)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, pin, _, _, err = repo.GetTrackDetailsForRedownload(t.Context(), "album/Other Song.mp3")
	if err != nil || pin != "" {
		t.Fatalf("ambiguous track inherited a title-only pin: pin=%q err=%v", pin, err)
	}
}

func TestDeleteLibraryFilesNeverFallsBackToDecodedOrStagedNeighbor(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := t.Context()
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	svc := NewService(ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		TmpSandbox:   env.TmpSandbox,
		Repo:         NewRepository(env.DB.Conn()),
		LibraryIndex: index,
	})
	const literal = "Album/100%25.mp3"
	const neighbor = "Album/100%.mp3"
	for _, path := range []string{literal, neighbor, "Album/shared.MP3", "Album/shared.mp3", "Album/100%25.lrc", "Album/100%.lrc", "Album/shared.lrc", "Album/cover.jpg"} {
		full, err := env.MusicSandbox.Resolve(path, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(path), 0644); err != nil {
			t.Fatal(err)
		}
	}
	staged, err := env.TmpSandbox.Resolve(literal, false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(staged), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("staged"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := index.ScanAll(ctx); err != nil {
		t.Fatal(err)
	}
	result, err := svc.deleteBatch(ctx, []string{literal, "Album/shared.MP3"}, true)
	if err != nil || len(result.DeletedPaths) != 2 || len(result.FailedPaths) != 0 {
		t.Fatalf("delete: %+v %v", result, err)
	}
	for _, path := range []string{literal, "Album/100%25.lrc", "Album/shared.MP3"} {
		full, _ := env.MusicSandbox.Resolve(path, false, sandbox.LiteralPath)
		if _, err := os.Stat(full); !os.IsNotExist(err) {
			t.Fatalf("selected object still exists: %q %v", path, err)
		}
	}
	for _, path := range []string{literal, "Album", "Album/cover.jpg"} {
		if _, err := svc.deleteFile(ctx, path, true); err == nil {
			t.Fatalf("unsafe delete accepted: %q", path)
		}
	}
	for _, path := range []string{neighbor, "Album/100%.lrc", "Album/shared.mp3", "Album/shared.lrc", "Album/cover.jpg"} {
		full, _ := env.MusicSandbox.Resolve(path, false, sandbox.LiteralPath)
		if data, err := os.ReadFile(full); err != nil || string(data) != path {
			t.Fatalf("unselected object changed: %q %v", path, err)
		}
	}
	if data, err := os.ReadFile(staged); err != nil || string(data) != "staged" {
		t.Fatalf("staged identity changed: %v", err)
	}
}
