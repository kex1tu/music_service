package filemanager_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/core/auth"
	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/db"
	"music-manager/internal/features/downloader"
	"music-manager/internal/features/filemanager"
	"music-manager/internal/testkit"
)

type mockOrganizer struct {
	renamed []string
}

func (m *mockOrganizer) RenameFile(oldRel, newRel string) ([]string, error) {
	m.renamed = append(m.renamed, newRel)
	return []string{newRel}, nil
}

func (m *mockOrganizer) SyncCompanions(oldBaseRel, newBaseRel string) error {
	return nil
}

func setupFileManagerEnv(t *testing.T) (*testkit.TestEnv, *filemanager.Module) {
	t.Helper()
	env := testkit.NewEnv(t)

	repo := filemanager.NewRepository(env.DB.Conn())
	svc := filemanager.NewService(filemanager.ServiceConfig{
		MusicSandbox: env.MusicSandbox,
		TmpSandbox:   env.TmpSandbox,
		Repo:         repo,
	})

	mod := filemanager.NewModule(svc)
	r := chi.NewRouter()
	authMiddleware := auth.Middleware(env.SecretKey)
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware)
		mod.RegisterRoutes(r)
	})

	env.Mount(r)
	env.SetAuthUser("admin")

	return env, mod
}

func TestFileManager_ListFiles(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	// Создаем тестовую структуру директорий и MP3
	env.CreateDummyMP3("Album1/01. Track.mp3", "Track 1", "Artist 1", "Album 1")
	env.CreateDummyMP3("Album1/02. Track.mp3", "Track 2", "Artist 1", "Album 1")

	// 1. Проверяем открытие папки Album1
	resp := env.Get("/files?path=Album1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var res filemanager.DirectoryListingResponse
	body := env.ReadBody(resp)
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}

	if len(res.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(res.Items))
	}
	if res.Items[0].Title != "Track 1" || res.Items[1].Title != "Track 2" {
		t.Errorf("unexpected track titles: %+v", res.Items)
	}
	if res.Items[0].Type != "file" {
		t.Errorf("expected item.Type == 'file', got %q", res.Items[0].Type)
	}

	// 2. Проверяем открытие корня (path="" и без параметров) - именно здесь был баг "invalid file path"
	for _, rootURL := range []string{"/files?path=", "/files", "/api/files"} {
		respRoot := env.Get(rootURL)
		if respRoot.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK for root query %q, got %d: %s", rootURL, respRoot.StatusCode, env.ReadBody(respRoot))
		}

		var rootRes filemanager.DirectoryListingResponse
		if err := json.Unmarshal(env.ReadBody(respRoot), &rootRes); err != nil {
			t.Fatalf("failed to decode root json for %q: %v", rootURL, err)
		}

		if len(rootRes.Breadcrumbs) == 0 || rootRes.Breadcrumbs[0].Name != "Корень" {
			t.Errorf("expected breadcrumbs[0].Name == 'Корень', got: %+v", rootRes.Breadcrumbs)
		}
		if len(rootRes.Items) != 1 {
			t.Fatalf("expected 1 folder in root, got %d", len(rootRes.Items))
		}
		if rootRes.Items[0].Name != "Album1" || rootRes.Items[0].Type != "directory" {
			t.Errorf("unexpected root item: %+v", rootRes.Items[0])
		}
		if rootRes.Items[0].TrackCount == nil || *rootRes.Items[0].TrackCount != 2 {
			t.Errorf("expected TrackCount == 2 for Album1, got: %v", rootRes.Items[0].TrackCount)
		}
	}

	// 3. Проверяем рекурсивный запрос корня (?recursive=true)
	respRec := env.Get("/files?recursive=true")
	if respRec.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for recursive root, got %d", respRec.StatusCode)
	}
	var recRes filemanager.DirectoryListingResponse
	if err := json.Unmarshal(env.ReadBody(respRec), &recRes); err != nil {
		t.Fatalf("failed to decode recursive json: %v", err)
	}
	if len(recRes.Items) != 2 {
		t.Fatalf("expected 2 recursive items, got %d", len(recRes.Items))
	}
	for _, item := range recRes.Items {
		if item.Type != "file" {
			t.Errorf("expected all recursive items to have type 'file', got %q for %s", item.Type, item.Path)
		}
	}
}

func TestFileManager_SearchDirectories(t *testing.T) {
	env, _ := setupFileManagerEnv(t)
	env.CreateDummyMP3("Артист/Релиз A/01.mp3", "A", "Артист", "Релиз A")
	env.CreateDummyMP3("Артист/Релиз B/01.mp3", "B", "Артист", "Релиз B")
	emptyPath, err := env.MusicSandbox.Resolve("Пустой релиз", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.MkdirAll(emptyPath, 0755); err != nil {
		t.Fatal(err)
	}
	percentPath, err := env.MusicSandbox.Resolve("Процент %25 релиз", false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.MkdirAll(percentPath, 0755); err != nil {
		t.Fatal(err)
	}
	encodedLookingPath, err := env.MusicSandbox.Resolve("Процент %2f релиз", false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.MkdirAll(encodedLookingPath, 0755); err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	if err := os.Mkdir(filepath.Join(external, "Секретный релиз"), 0755); err != nil {
		t.Fatal(err)
	}
	linkPath, err := env.MusicSandbox.Resolve("Внешний линк", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, linkPath); err != nil {
		t.Fatal(err)
	}

	type result struct {
		Items []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"items"`
		Total  int `json:"total"`
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	read := func(rawURL string) result {
		t.Helper()
		resp := env.Get(rawURL)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d: %s", rawURL, resp.StatusCode, env.ReadBody(resp))
		}
		var got result
		if err := json.Unmarshal(env.ReadBody(resp), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := read("/files/directories?query=" + url.QueryEscape("релиз"))
	if got.Total != 5 || len(got.Items) != 5 {
		t.Fatalf("expected two releases and three empty directories, got %+v", got)
	}
	if got.Items[0].Path != "Артист/Релиз A" || got.Items[1].Path != "Артист/Релиз B" || got.Items[2].Path != "Процент %25 релиз" || got.Items[3].Path != "Процент %2f релиз" || got.Items[4].Path != "Пустой релиз" {
		t.Fatalf("unexpected paths/order: %+v", got.Items)
	}
	for _, item := range got.Items[2:4] {
		resp := env.Get("/files?path=" + url.QueryEscape(item.Path))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("search result %q cannot be opened: %d: %s", item.Path, resp.StatusCode, env.ReadBody(resp))
		}
		var listing filemanager.DirectoryListingResponse
		if err := json.Unmarshal(env.ReadBody(resp), &listing); err != nil {
			t.Fatal(err)
		}
		if listing.CurrentPath != item.Path || len(listing.Breadcrumbs) != 2 || listing.Breadcrumbs[1].Path != item.Path {
			t.Fatalf("incorrect listing for %q: %+v", item.Path, listing)
		}
	}
	page := read("/files/directories?query=" + url.QueryEscape("артист") + "&limit=1&offset=1")
	if page.Total != 3 || page.Limit != 1 || page.Offset != 1 || len(page.Items) != 1 || page.Items[0].Path != "Артист/Релиз A" {
		t.Fatalf("unexpected page: %+v", page)
	}
	if got := read("/files/directories?query=" + url.QueryEscape("Секретный")); got.Total != 0 {
		t.Fatalf("symlink escaped library: %+v", got)
	}
	for _, rawURL := range []string{
		"/files?path=" + url.QueryEscape("../outside"),
		"/files?path=%2e%2e%2foutside",
		"/files?path=" + url.QueryEscape("Внешний линк/Секретный релиз"),
		"/files?path=%00",
	} {
		resp := env.Get(rawURL)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: expected 403, got %d: %s", rawURL, resp.StatusCode, env.ReadBody(resp))
		}
	}
	for _, rawURL := range []string{"/files/directories?limit=0", "/files/directories?offset=-1", "/files/directories?query=%00"} {
		resp := env.Get(rawURL)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", rawURL, resp.StatusCode)
		}
	}
	env.ClearAuth()
	if resp := env.Get("/files/directories"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", resp.StatusCode)
	}
}

func TestFileManager_StreamAudio_RFC7233Range(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	dummyPath := env.CreateDummyMP3("TestStream/song.mp3", "StreamSong", "Artist", "Album")
	fi, _ := os.Stat(dummyPath)

	req := env.NewRequest("GET", "/files/stream?path=TestStream/song.mp3", nil)
	req.Header.Set("Range", "bytes=0-99")

	resp := env.Do(req)

	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", resp.StatusCode)
	}

	cr := resp.Header.Get("Content-Range")
	expectedPrefix := "bytes 0-99/"
	if !strings.HasPrefix(cr, expectedPrefix) {
		t.Errorf("expected Content-Range starting with %q, got %q", expectedPrefix, cr)
	}

	body := env.ReadBody(resp)
	if len(body) != 100 {
		t.Errorf("expected 100 bytes, got %d (file size: %d)", len(body), fi.Size())
	}
}

func TestFileManager_StreamTrack_AndMetadata(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	path := env.CreateDummyMP3("SingleAlbum/01. Song.mp3", "Awesome Title", "Cool Artist", "SingleAlbum")

	// Индексируем в базу SQLite
	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (1, 'Cool Artist', 'cool artist')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (1, 'SingleAlbum', 'singlealbum', 1, 'SingleAlbum')")
	_, err := env.DB.Conn().Exec(`
		INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, bitrate, duration, file_hash, mtime)
		VALUES (42, 1, 1, 'Awesome Title', 'awesome title', 'SingleAlbum/01. Song.mp3', 2048, 320, 180.0, 'aabbcc1122334455', 123456.0)
	`)
	if err != nil {
		t.Fatalf("failed to insert track: %v", err)
	}

	// 1. Проверяем метаданные по числовому ID
	respMeta := env.Get("/api/tracks/42/metadata")
	if respMeta.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", respMeta.StatusCode)
	}
	var meta filemanager.TrackMetadataResponse
	if err := json.Unmarshal(env.ReadBody(respMeta), &meta); err != nil {
		t.Fatalf("failed to unmarshal metadata: %v", err)
	}
	if meta.Title != "Awesome Title" || meta.Artist != "Cool Artist" {
		t.Errorf("unexpected metadata: %+v", meta)
	}

	// 2. Проверяем стриминг по хэшу
	reqStream := env.NewRequest("GET", "/api/tracks/aabbcc1122334455/stream", nil)
	reqStream.Header.Set("Range", "bytes=0-50")
	respStream := env.Do(reqStream)

	if respStream.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", respStream.StatusCode)
	}
	if len(env.ReadBody(respStream)) != 51 {
		t.Errorf("expected 51 bytes for bytes=0-50 range")
	}

	audio, err := os.ReadFile(path)
	if err != nil || len(audio) < 2 {
		t.Fatalf("invalid audio fixture: %d bytes, error = %v", len(audio), err)
	}
	n := len(audio)
	lastByte := fmt.Sprintf("bytes %d-%d/%d", n-1, n-1, n)
	for _, tc := range []struct {
		name, requestRange, contentRange string
		status                           int
	}{
		{"suffix byte", "bytes=-1", lastByte, http.StatusPartialContent},
		{"end clipped to EOF", fmt.Sprintf("bytes=%d-%d", n-1, n+10), lastByte, http.StatusPartialContent},
		{"start at EOF", fmt.Sprintf("bytes=%d-", n), fmt.Sprintf("bytes */%d", n), http.StatusRequestedRangeNotSatisfiable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := env.NewRequest(http.MethodGet, "/api/tracks/42/stream", nil)
			req.Header.Set("Range", tc.requestRange)
			resp := env.Do(req)
			body := env.ReadBody(resp)
			if resp.StatusCode != tc.status || resp.Header.Get("Content-Range") != tc.contentRange {
				t.Fatalf("range %q: HTTP %d, Content-Range = %q", tc.requestRange, resp.StatusCode, resp.Header.Get("Content-Range"))
			}
			if tc.status == http.StatusPartialContent && !bytes.Equal(body, audio[n-1:]) {
				t.Fatalf("range %q returned %d bytes, want the last byte of the fixture", tc.requestRange, len(body))
			}
		})
	}

	// 3. Проверяем xHTTP чанки алиас
	respChunk := env.Get("/api/library/stream/42/chunks/part1")
	if respChunk.StatusCode != http.StatusOK && respChunk.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 200 or 206 from chunk alias, got %d", respChunk.StatusCode)
	}
}

func TestFileManager_RenameFile_AndCompanion(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	env.CreateDummyMP3("RenameAlbum/01. OldTrack.mp3", "OldTrack", "Artist", "RenameAlbum")

	// Создаем сопутствующий текст песни .lrc
	lrcAbs, _ := env.MusicSandbox.Resolve("RenameAlbum/01. OldTrack.lrc", false)
	_ = os.WriteFile(lrcAbs, []byte("[00:01.00] Test Lyrics"), 0644)

	// Индексируем в базу
	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (1, 'Artist', 'artist')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (1, 'RenameAlbum', 'renamealbum', 1, 'RenameAlbum')")
	_, err := env.DB.Conn().Exec("INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime) VALUES (10, 1, 1, 'OldTrack', 'oldtrack', 'RenameAlbum/01. OldTrack.mp3', 2048, 123456.0)")
	if err != nil {
		t.Fatalf("failed to insert track: %v", err)
	}

	reqBody := filemanager.RenameRequest{
		OldPath: "RenameAlbum/01. OldTrack.mp3",
		NewPath: "RenameAlbum/01. NewTrack.mp3",
	}

	resp := env.PostJSON("/files/rename", reqBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", resp.StatusCode, string(env.ReadBody(resp)))
	}

	// Проверяем, что исходного файла нет, а новый есть
	oldAbs, _ := env.MusicSandbox.Resolve("RenameAlbum/01. OldTrack.mp3", false)
	newAbs, _ := env.MusicSandbox.Resolve("RenameAlbum/01. NewTrack.mp3", false)
	if _, err := os.Stat(oldAbs); !os.IsNotExist(err) {
		t.Errorf("old file still exists")
	}
	if _, err := os.Stat(newAbs); err != nil {
		t.Errorf("new file does not exist: %v", err)
	}

	// Проверяем, что .lrc переместился
	newLrcAbs, _ := env.MusicSandbox.Resolve("RenameAlbum/01. NewTrack.lrc", false)
	if _, err := os.Stat(newLrcAbs); err != nil {
		t.Errorf("companion .lrc was not moved: %v", err)
	}

	// Проверяем обновление записи в SQLite
	var dbPath string
	_ = env.DB.Conn().QueryRow("SELECT file_path FROM tracks WHERE id = 10").Scan(&dbPath)
	if dbPath != "RenameAlbum/01. NewTrack.mp3" {
		t.Errorf("expected db file_path 'RenameAlbum/01. NewTrack.mp3', got %q", dbPath)
	}
}

func TestFileManager_DeleteFile_AndCleanup(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	env.CreateDummyMP3("DeleteAlbum/01. Track.mp3", "Track", "Artist", "DeleteAlbum")
	lrcAbs, _ := env.MusicSandbox.Resolve("DeleteAlbum/01. Track.lrc", false)
	_ = os.WriteFile(lrcAbs, []byte("[00:01.00] Delete me"), 0644)

	// Запись в SQLite
	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (2, 'Artist', 'artist')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (2, 'DeleteAlbum', 'deletealbum', 2, 'DeleteAlbum')")
	_, err := env.DB.Conn().Exec("INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime) VALUES (20, 2, 2, 'Track', 'track', 'DeleteAlbum/01. Track.mp3', 2048, 123456.0)")
	if err != nil {
		t.Fatalf("failed to insert track: %v", err)
	}

	req := env.NewRequest("DELETE", "/files?path="+url.QueryEscape("DeleteAlbum/01. Track.mp3"), nil)
	resp := env.Do(req)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// Проверяем удаление из базы
	var count int
	_ = env.DB.Conn().QueryRow("SELECT COUNT(*) FROM tracks WHERE id = 20").Scan(&count)
	if count != 0 {
		t.Errorf("track still exists in db")
	}

	// Проверяем удаление .lrc
	if _, err := os.Stat(lrcAbs); !os.IsNotExist(err) {
		t.Errorf("companion .lrc was not deleted")
	}

	// 2. Тестирование пакетного удаления треков
	env.CreateDummyMP3("BatchDelete/01. TrackA.mp3", "TrackA", "Artist", "BatchDelete")
	env.CreateDummyMP3("BatchDelete/02. TrackB.mp3", "TrackB", "Artist", "BatchDelete")
	batchReq := filemanager.DeleteRequest{
		Paths: []string{
			"BatchDelete/01. TrackA.mp3",
			"BatchDelete/02. TrackB.mp3",
		},
	}
	respBatch := env.Do(env.NewRequest("DELETE", "/files", batchReq))
	if respBatch.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for batch delete, got %d: %s", respBatch.StatusCode, string(env.ReadBody(respBatch)))
	}
	fA, _ := env.MusicSandbox.Resolve("BatchDelete/01. TrackA.mp3", false)
	fB, _ := env.MusicSandbox.Resolve("BatchDelete/02. TrackB.mp3", false)
	if _, err := os.Stat(fA); !os.IsNotExist(err) {
		t.Errorf("batch file A still exists")
	}
	if _, err := os.Stat(fB); !os.IsNotExist(err) {
		t.Errorf("batch file B still exists")
	}

	// 3. Тестирование удаления каталога / альбома
	env.CreateDummyMP3("AlbumToDelete/01. Trk.mp3", "Trk", "Artist", "AlbumToDelete")
	respDir := env.Do(env.NewRequest("DELETE", "/files?path="+url.QueryEscape("AlbumToDelete"), nil))
	if respDir.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for directory delete, got %d: %s", respDir.StatusCode, string(env.ReadBody(respDir)))
	}
	dirAbs, _ := env.MusicSandbox.Resolve("AlbumToDelete", false)
	if _, err := os.Stat(dirAbs); !os.IsNotExist(err) {
		t.Errorf("deleted directory still exists on disk")
	}

	// 4. Попытка удалить корень должна быть заблокирована
	respRoot := env.Do(env.NewRequest("DELETE", "/files?path=", nil))
	if respRoot.StatusCode == http.StatusOK {
		t.Errorf("expected error when trying to delete root directory, got 200 OK")
	}
}

func TestFileManager_PathTraversal_Security(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	badPaths := []string{
		"../../etc/passwd",
		"../../../root/.bashrc",
		"/etc/shadow",
		"folder/../../outside.mp3",
		"folder/safe.mp3%00.exe",
	}

	for _, bad := range badPaths {
		t.Run("List_"+bad, func(t *testing.T) {
			resp := env.Get("/files?path=" + bad)
			if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusNotFound {
				t.Errorf("expected 403, 400 or 404 for path %q, got %d", bad, resp.StatusCode)
			}
		})

		t.Run("Stream_"+bad, func(t *testing.T) {
			resp := env.Get("/files/stream?path=" + bad)
			if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusNotFound {
				t.Errorf("expected 403, 400 or 404 for stream %q, got %d", bad, resp.StatusCode)
			}
		})
	}
}

func TestFileManager_SearchLibrary(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (10, 'SearchArtist', 'searchartist')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (10, 'SearchAlbum', 'searchalbum', 10, 'SearchAlbum')")
	_, err := env.DB.Conn().Exec("INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_size, mtime) VALUES (100, 10, 10, 'SearchTrack', 'searchtrack', 'SearchAlbum/01. SearchTrack.mp3', 2048, 123456.0)")
	if err != nil {
		t.Fatalf("failed to insert search track: %v", err)
	}

	resp := env.Get("/files/search?q=Search")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var res filemanager.SearchLibraryResult
	if err := json.Unmarshal(env.ReadBody(resp), &res); err != nil {
		t.Fatalf("failed to decode search result: %v", err)
	}

	if len(res.Tracks) != 1 || res.Tracks[0].Title != "SearchTrack" {
		t.Errorf("expected 1 track, got %+v", res.Tracks)
	}
	if len(res.Albums) != 1 || res.Albums[0].Title != "SearchAlbum" {
		t.Errorf("expected 1 album, got %+v", res.Albums)
	}
	if len(res.Artists) != 1 || res.Artists[0].Name != "SearchArtist" {
		t.Errorf("expected 1 artist, got %+v", res.Artists)
	}

	if _, err := db.UpsertLocalAlbum(t.Context(), env.DB.Conn(), "SearchAlbum", 10, `SearchArtist\\Collaborator`, 2026, "SearchAlbum", false); err != nil {
		t.Fatal(err)
	}
	resp = env.Get("/files/search?q=Collaborator")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	res = filemanager.SearchLibraryResult{}
	if err := json.Unmarshal(env.ReadBody(resp), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || res.Albums[0].ID != 10 || res.Albums[0].AlbumArtist != `SearchArtist\\Collaborator` ||
		len(res.Artists) != 1 || res.Artists[0].FolderPath != "SearchAlbum" || len(res.Tracks) != 0 {
		t.Fatalf("unexpected search results for an album-only collaborator: %+v", res)
	}
}

func TestFileManager_ListLibraryTracks(t *testing.T) {
	env, _ := setupFileManagerEnv(t)

	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (1, 'Art', 'art')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path) VALUES (1, 'Alb', 'alb', 1, 'Alb')")
	for i := 1; i <= 3; i++ {
		_, err := env.DB.Conn().Exec(`
			INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_hash, file_size, mtime)
			VALUES (?, 1, 1, ?, 'clean', ?, ?, 2048, 123456.0)
		`, i, "Title "+strconv.Itoa(i), "Alb/0"+strconv.Itoa(i)+". Track.mp3", "hash"+strconv.Itoa(i))
		if err != nil {
			t.Fatalf("failed to insert track %d: %v", i, err)
		}
	}

	resp := env.Get("/api/library/tracks?limit=2&offset=0")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var page filemanager.LibraryTracksResponse
	if err := json.Unmarshal(env.ReadBody(resp), &page); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if page.Total != 3 {
		t.Errorf("expected total 3, got %d", page.Total)
	}
	if len(page.Tracks) != 2 {
		t.Errorf("expected 2 tracks, got %d", len(page.Tracks))
	}
}

func setupFileManagerWithRedownloadEnv(t *testing.T) (*testkit.TestEnv, *downloader.Service) {
	t.Helper()
	env := testkit.NewEnv(t)
	queue := downloader.NewService(downloader.ServiceConfig{Repo: downloader.NewRepository(env.DB.Conn()), MusicSandbox: env.MusicSandbox, TmpSandbox: env.TmpSandbox})
	t.Cleanup(func() { _ = queue.Close() })

	repo := filemanager.NewRepository(env.DB.Conn())
	svc := filemanager.NewService(filemanager.ServiceConfig{
		MusicSandbox:    env.MusicSandbox,
		TmpSandbox:      env.TmpSandbox,
		Repo:            repo,
		RedownloadQueue: queue,
	})

	mod := filemanager.NewModule(svc)
	r := chi.NewRouter()
	authMiddleware := auth.Middleware(env.SecretKey)
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware)
		mod.RegisterRoutes(r)
	})

	env.Mount(r)
	env.SetAuthUser("admin")

	return env, queue
}

func TestFileManager_Redownload_Track(t *testing.T) {
	env, queue := setupFileManagerWithRedownloadEnv(t)

	// Создаем тестовый файл на диске
	env.CreateDummyMP3("Linkin Park/Meteora/01. Foreword.mp3", "Foreword", "Linkin Park", "Meteora")
	// Заполняем базу
	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (1, 'Linkin Park', 'linkin park')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path, deezer_id) VALUES (1, 'Meteora', 'meteora', 1, 'Linkin Park/Meteora', '1234')")
	_, _ = env.DB.Conn().Exec(`
		INSERT INTO tracks (id, album_id, artist_id, title, clean_title, file_path, file_hash, file_size, mtime, deezer_id)
		VALUES (1, 1, 1, 'Foreword', 'foreword', 'Linkin Park/Meteora/01. Foreword.mp3', 'h1', 100, 100.0, '5678')
	`)

	// 1. Повторное скачивание с delete_existing: true
	payload := map[string]interface{}{
		"path":            "Linkin Park/Meteora/01. Foreword.mp3",
		"delete_existing": true,
	}
	resp := env.PostJSON("/files/redownload", payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", resp.StatusCode, env.ReadBody(resp))
	}

	var res filemanager.RedownloadResponse
	if err := json.Unmarshal(env.ReadBody(resp), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !res.Success {
		t.Errorf("expected success true, got false")
	}
	job, ok := queue.GetJob(res.JobID)
	if !ok || !job.Snapshot().IsRedownload || job.Snapshot().Status != downloader.StatusWaitingSource {
		t.Fatalf("expected staged redownload waiting for source, got %+v", job)
	}
	if res.Deleted {
		t.Errorf("original must remain until acceptance")
	}

	// Original remains available until the staged download is reviewed.
	fullPath, _ := env.MusicSandbox.Resolve("Linkin Park/Meteora/01. Foreword.mp3", false)
	if _, err := os.Stat(fullPath); err != nil {
		t.Errorf("original must remain: %v", err)
	}
}

func TestFileManager_Redownload_Album(t *testing.T) {
	env, queue := setupFileManagerWithRedownloadEnv(t)

	// Создаем тестовую директорию альбома
	env.CreateDummyMP3("Queen/A Night at the Opera/01. Bohemian Rhapsody.mp3", "Bohemian Rhapsody", "Queen", "A Night at the Opera")
	_, _ = env.DB.Conn().Exec("INSERT INTO artists (id, name, clean_name) VALUES (1, 'Queen', 'queen')")
	_, _ = env.DB.Conn().Exec("INSERT INTO albums (id, title, clean_title, artist_id, folder_path, deezer_id) VALUES (1, 'A Night at the Opera', 'a night at the opera', 1, 'Queen/A Night at the Opera', '9999')")
	_, err := env.DB.Conn().Exec(`INSERT INTO tracks (album_id, artist_id, title, clean_title, file_path, file_size, mtime)
		VALUES (1, 1, 'Bohemian Rhapsody', 'bohemian rhapsody', 'Queen/A Night at the Opera/01. Bohemian Rhapsody.mp3', 100, 100)`)
	if err != nil {
		t.Fatal(err)
	}

	// Повторное скачивание альбома
	payload := map[string]interface{}{
		"path":            "Queen/A Night at the Opera",
		"type":            "album",
		"delete_existing": true,
	}
	resp := env.PostJSON("/files/redownload", payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", resp.StatusCode, env.ReadBody(resp))
	}

	var res filemanager.RedownloadResponse
	if err := json.Unmarshal(env.ReadBody(resp), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !res.Success {
		t.Errorf("expected success true")
	}
	job, ok := queue.GetJob(res.JobID)
	if !ok || !job.Snapshot().IsRedownload || job.Snapshot().Status != downloader.StatusWaitingSource {
		t.Fatalf("expected album redownload waiting for source, got %+v", job)
	}
	if res.Type != "album" {
		t.Errorf("expected type 'album', got %q", res.Type)
	}
}

func TestFileManager_Redownload_PathTraversalSecurity(t *testing.T) {
	env, _ := setupFileManagerWithRedownloadEnv(t)

	payload := map[string]interface{}{
		"path":            "../../etc/passwd",
		"delete_existing": false,
	}
	resp := env.PostJSON("/files/redownload", payload)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for path traversal, got %d", resp.StatusCode)
	}
}


func TestFileManagerDeleteLibraryTrackRemovesSupportedSidecarsAndPreservesNeighbors(t *testing.T) {
	env, _ := setupFileManagerEnv(t)
	selected := env.CreateDummyMP3("Album/01.mp3", "Selected", "Artist", "Album")
	neighbor := env.CreateDummyMP3("Album/02.mp3", "Neighbor", "Artist", "Album")
	extensions := []string{".lrc", ".txt", ".jpg", ".jpeg", ".png", ".webp"}
	for _, ext := range extensions {
		if err := os.WriteFile(strings.TrimSuffix(selected, ".mp3")+ext, []byte("selected"+ext), 0600); err != nil { t.Fatal(err) }
		if err := os.WriteFile(strings.TrimSuffix(neighbor, ".mp3")+ext, []byte("neighbor"+ext), 0600); err != nil { t.Fatal(err) }
	}
	for name, content := range map[string]string{"cover.jpg":"shared-cover","folder.jpg":"folder-cover","front.png":"front-cover"} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(selected), name), []byte(content), 0600); err != nil { t.Fatal(err) }
	}
	resp := env.Do(env.NewRequest(http.MethodDelete, "/files?library_files=true", map[string]any{"paths": []string{"Album/01.mp3"}}))
	if resp.StatusCode != http.StatusOK { t.Fatalf("delete status=%d body=%s", resp.StatusCode, env.ReadBody(resp)) }
	body := env.ReadBody(resp)
	if !strings.Contains(string(body), "Album/01.mp3") { t.Fatalf("delete response did not confirm selected path: %s", body) }
	if _, err := os.Stat(selected); !os.IsNotExist(err) { t.Fatalf("selected MP3 still exists: %v", err) }
	for _, ext := range extensions {
		if _, err := os.Stat(strings.TrimSuffix(selected, ".mp3")+ext); !os.IsNotExist(err) { t.Fatalf("selected sidecar %s still exists: %v", ext, err) }
		if _, err := os.Stat(strings.TrimSuffix(neighbor, ".mp3")+ext); err != nil { t.Fatalf("neighbor sidecar %s was changed: %v", ext, err) }
	}
	if _, err := os.Stat(neighbor); err != nil { t.Fatalf("neighbor MP3 was changed: %v", err) }
	for name := range map[string]string{"cover.jpg":"","folder.jpg":"","front.png":""} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(selected), name)); err != nil { t.Fatalf("shared album artwork %s was removed: %v", name, err) }
	}
}

func TestFileManagerDeletePreflightsSidecarsBeforeRemovingMP3(t *testing.T) {
	env, _ := setupFileManagerEnv(t)
	selected := env.CreateDummyMP3("Album/03.mp3", "Selected", "Artist", "Album")
	base := strings.TrimSuffix(selected, ".mp3")
	for _, ext := range []string{".lrc", ".png"} {
		if err := os.WriteFile(base+ext, []byte("keep-"+ext), 0600); err != nil { t.Fatal(err) }
	}
	if err := os.Mkdir(base+".webp", 0700); err != nil { t.Fatal(err) }
	resp := env.Do(env.NewRequest(http.MethodDelete, "/files?library_files=true", map[string]any{"paths": []string{"Album/03.mp3"}}))
	_ = env.ReadBody(resp)
	if _, err := os.Stat(selected); err != nil { t.Fatalf("MP3 was removed before sidecar preflight completed: %v", err) }
	for _, ext := range []string{".lrc", ".png"} {
		if _, err := os.Stat(base+ext); err != nil { t.Fatalf("sidecar %s was removed before preflight completed: %v", ext, err) }
	}
}
