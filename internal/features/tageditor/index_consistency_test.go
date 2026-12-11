package tageditor_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/core/auth"
	"music-manager/internal/features/tageditor"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

// indexSnapshot excludes bookkeeping timestamps and regenerated audit row IDs.
func indexSnapshot(t *testing.T, env *testkit.TestEnv) map[string][]string {
	t.Helper()
	result := map[string][]string{}
	for _, table := range []string{"tracks", "albums", "artists", "album_artists", "genres", "track_genres", "audit_issues", "library_index_pending"} {
		result[table] = nil
		rows, err := env.DB.Conn().Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			dest := make([]any, len(columns))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			record := map[string]any{}
			for i, name := range columns {
				if name == "created_at" || name == "updated_at" || (table == "audit_issues" && name == "id") {
					continue
				}
				record[name] = values[i]
			}
			data, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			result[table] = append(result[table], string(data))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		sort.Strings(result[table])
	}
	return result
}

func assertScanUnchanged(t *testing.T, env *testkit.TestEnv, count int) {
	t.Helper()
	before := indexSnapshot(t, env)
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
	if n, err := index.ScanAll(t.Context()); err != nil || n != count {
		t.Fatalf("scan count=%d err=%v", n, err)
	}
	after := indexSnapshot(t, env)
	for table, rows := range before {
		if !reflect.DeepEqual(rows, after[table]) {
			t.Errorf("scan changed %s\nbefore %v\nafter %v", table, rows, after[table])
		}
	}
}

func assertSQLCount(t *testing.T, env *testkit.TestEnv, want int, query string, args ...any) {
	t.Helper()
	var got int
	if err := env.DB.Conn().QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s: got %d want %d", query, got, want)
	}
}

func TestTagEditorSingleIndexMatchesScan(t *testing.T) {
	for _, indexed := range []bool{false, true} {
		t.Run(fmt.Sprint(indexed), func(t *testing.T) {
			env, _ := setupTagEditorTest(t)
			const path = "Old/song.mp3"
			env.CreateDummyMP3(path, "Old", "Artist", "Old Album")
			index := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
			var oldID int64
			if indexed {
				if _, err := index.ScanAll(t.Context()); err != nil {
					t.Fatal(err)
				}
				if err := env.DB.Conn().QueryRow("SELECT id FROM tracks WHERE file_path = ?", path).Scan(&oldID); err != nil {
					t.Fatal(err)
				}
			}
			tags := id3.TrackTags{Path: path, Title: "Edited", Artist: "Edited Artist", Album: "New Album", AlbumArtist: `Edited Artist\\Guest`, Genre: `Rock\\Jazz`, TrackNumber: 1, TrackTotal: 1, Year: 2026}
			for _, genre := range []string{`Rock\\Jazz`, ""} {
				tags.Genre = genre
				resp := env.PostJSON("/tags", tags)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("save: %s", env.ReadBody(resp))
				}
				resp.Body.Close()
				assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks t JOIN albums a ON a.id=t.album_id WHERE t.title='Edited' AND a.title='New Album'")
				assertSQLCount(t, env, 1, "SELECT count(*) FROM album_artists aa JOIN artists a ON a.id=aa.artist_id WHERE aa.position=2 AND a.name='Guest'")
				want := 2
				if genre == "" {
					want = 0
				}
				assertSQLCount(t, env, want, "SELECT count(*) FROM track_genres")
				assertSQLCount(t, env, 1, "SELECT count(*) FROM albums WHERE present_tracks_count=1 AND total_tracks=1")
				if indexed {
					assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE id=? AND file_path=?", oldID, path)
				}
				updated, err := env.DB.SearchLibrary(t.Context(), "Edited", 10)
				if err != nil {
					t.Fatal(err)
				}
				if len(updated.Tracks) != 1 || updated.Tracks[0].Path != path || updated.Tracks[0].Title != tags.Title {
					t.Fatalf("updated track missing from search: %+v", updated.Tracks)
				}
				stale, err := env.DB.SearchLibrary(t.Context(), "Old", 10)
				if err != nil {
					t.Fatal(err)
				}
				if len(stale.Tracks) != 0 {
					t.Fatalf("old title remains in search: %+v", stale.Tracks)
				}
				assertScanUnchanged(t, env, 1)
			}
		})
	}
}

func TestTagEditorBatchIndexMatchesScan(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	env.CreateDummyMP3("Album - Artist/01. Song.mp3", "Occupied", "Artist", "Album")
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
	if _, err := index.ScanAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	first, err := testkit.CreateDummyMP3(env.TmpSandbox, "job/one.mp3", "One", "Artist", "Album")
	if err != nil {
		t.Fatal(err)
	}
	const lyrics = "[00:01.00]First line"
	stagingLyrics := env.CreateDummyFile(env.TmpSandbox, "job/one.lrc", []byte(lyrics))
	_, err = testkit.CreateDummyMP3(env.TmpSandbox, "job/two.mp3", "Two", "Artist", "Album")
	if err != nil {
		t.Fatal(err)
	}
	req := tageditor.BatchSaveRequest{SourceDir: "tmp_downloads/job", Tracks: []id3.TrackTags{
		{Path: "tmp_downloads/job/one.mp3", Title: "Song", Artist: "Artist", Album: "Album", AlbumArtist: "Artist", Genre: "Rock", TrackNumber: 1, TrackTotal: 2},
		{Path: "tmp_downloads/job/two.mp3", Title: "Second", Artist: "Artist", Album: "Album", AlbumArtist: "Artist", Genre: "Jazz", TrackNumber: 2, TrackTotal: 2},
	}}
	resp := env.PostJSON("/tags/batch", req)
	var res tageditor.BatchSaveResponse
	env.DecodeJSON(resp, &res)
	if !res.Success || len(res.Tracks) != 2 {
		t.Fatalf("batch failed: %+v", res)
	}
	const occupied = "Album - Artist/01. Song.mp3"
	if res.Tracks[0].Path == occupied || res.Tracks[1].Path != "Album - Artist/02. Second.mp3" {
		t.Fatalf("unexpected paths after canonical move with collision: %+v", res.Tracks)
	}
	assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE file_path=? AND title='Occupied'", occupied)
	movedTrack := res.Tracks[0].Path
	movedLyrics, err := env.MusicSandbox.Resolve(strings.TrimSuffix(movedTrack, filepath.Ext(movedTrack))+".lrc", false)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(movedLyrics); err != nil || string(data) != lyrics {
		t.Fatalf("companion lyrics were not moved with the track: %q, %v", data, err)
	}
	if _, err := os.Stat(stagingLyrics); !os.IsNotExist(err) {
		t.Fatalf("staging lyrics still exist: %v", err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("staging source still exists: %v", err)
	}
	for _, track := range res.Tracks {
		assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE file_path=? AND title=?", track.Path, track.Title)
	}
	assertSQLCount(t, env, 1, "SELECT count(*) FROM albums WHERE present_tracks_count=2 AND total_tracks=2")
	assertScanUnchanged(t, env, 3)
	req.SourceDir = res.DestinationDir
	req.Tracks = res.Tracks
	resp = env.PostJSON("/tags/batch", req)
	env.DecodeJSON(resp, &res)
	if !res.Success {
		t.Fatalf("retry failed: %+v", res)
	}
	assertSQLCount(t, env, 1, "SELECT count(*) FROM albums WHERE present_tracks_count=2 AND total_tracks=2")
	assertScanUnchanged(t, env, 3)
}

func TestTagEditorMissingIndexPreservesFiles(t *testing.T) {
	for _, editorIndex := range []bool{false, true} {
		t.Run(fmt.Sprint(editorIndex), func(t *testing.T) {
			env := testkit.NewEnv(t)
			env.SetAuthUser("admin")
			full := env.CreateDummyMP3("song.mp3", "Original", "Artist", "Album")
			before, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			org := organizer.NewService(env.MusicSandbox, env.TmpSandbox)
			cfg := tageditor.ServiceConfig{MusicSandbox: env.MusicSandbox, TmpSandbox: env.TmpSandbox, Organizer: org}
			if editorIndex {
				cfg.TrackIndex = scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
			}
			svc := tageditor.NewService(cfg)
			r := chi.NewRouter()
			r.Use(auth.DatabaseMiddleware(env.SecretKey, env.Accounts))
			tageditor.NewModule(svc).RegisterRoutes(r)
			env.Mount(r)
			if !editorIndex {
				resp := env.PostJSON("/tags", id3.TrackTags{Path: "song.mp3", Title: "Edited"})
				if resp.StatusCode != http.StatusInternalServerError {
					t.Fatalf("missing index: %d", resp.StatusCode)
				}
				resp.Body.Close()
			}
			resp := env.PostJSON("/tags/batch", tageditor.BatchSaveRequest{Tracks: []id3.TrackTags{{Path: "song.mp3", Title: "Edited", Album: "Album", Artist: "Artist"}}})
			if resp.StatusCode != http.StatusInternalServerError {
				t.Fatalf("missing organizer index: %d", resp.StatusCode)
			}
			resp.Body.Close()
			after, err := os.ReadFile(full)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("file changed without index")
			}
			_, err = testkit.CreateDummyMP3(env.TmpSandbox, "job/song.mp3", "Original", "Artist", "Album")
			if err != nil {
				t.Fatal(err)
			}
			beforeIndex := indexSnapshot(t, env)
			resp = env.PostJSON("/tags", id3.TrackTags{Path: "tmp_downloads/job/song.mp3", Title: "Staged"})
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("staging save: %s", env.ReadBody(resp))
			}
			resp.Body.Close()
			if !reflect.DeepEqual(beforeIndex, indexSnapshot(t, env)) {
				t.Fatal("staging save changed library index")
			}
			full, err = env.TmpSandbox.Resolve("job/song.mp3", true)
			if err != nil {
				t.Fatal(err)
			}
			tags, err := id3.ReadTags(full, "job/song.mp3")
			if err != nil || tags.Title != "Staged" {
				t.Fatalf("staging tags: %+v, %v", tags, err)
			}
			assertSQLCount(t, env, 0, "SELECT count(*) FROM tracks")
		})
	}
}

func TestTagEditorSingleIndexFailureRecovery(t *testing.T) {
	for _, trigger := range []string{"INSERT ON track_genres", "UPDATE OF present_tracks_count ON albums"} {
		t.Run(trigger, func(t *testing.T) {
			env, _ := setupTagEditorTest(t)
			env.CreateDummyMP3("song.mp3", "Original", "Artist", "Album")
			index := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
			if _, err := index.ScanAll(t.Context()); err != nil {
				t.Fatal(err)
			}
			before := indexSnapshot(t, env)
			if _, err := env.DB.Conn().Exec("CREATE TRIGGER reject_write BEFORE " + trigger + " BEGIN SELECT RAISE(ABORT, 'fixture failure'); END"); err != nil {
				t.Fatal(err)
			}
			resp := env.PostJSON("/tags", id3.TrackTags{Path: "song.mp3", Title: "Edited", Artist: "Artist", Album: "Album", Genre: "Jazz"})
			if resp.StatusCode != http.StatusInternalServerError {
				t.Fatalf("expected error: %s", env.ReadBody(resp))
			}
			resp.Body.Close()
			after := indexSnapshot(t, env)
			for table, rows := range before {
				if table != "library_index_pending" && !reflect.DeepEqual(rows, after[table]) {
					t.Fatalf("failed transaction changed %s", table)
				}
			}
			assertSQLCount(t, env, 1, "SELECT count(*) FROM library_index_pending")
			if _, err := env.DB.Conn().Exec("DROP TRIGGER reject_write"); err != nil {
				t.Fatal(err)
			}
			if err := index.RetryPending(t.Context()); err != nil {
				t.Fatal(err)
			}
			assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE title='Edited'")
			assertScanUnchanged(t, env, 1)
		})
	}
}

func TestTagEditorPartialBatchIndexMatchesScan(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	if _, err := testkit.CreateDummyMP3(env.TmpSandbox, "job/ready.mp3", "Ready", "Artist", "Album"); err != nil {
		t.Fatal(err)
	}
	resp := env.PostJSON("/tags/batch", tageditor.BatchSaveRequest{SourceDir: "tmp_downloads/job", Tracks: []id3.TrackTags{
		{Path: "tmp_downloads/job/ready.mp3", Title: "Ready", Artist: "Artist", Album: "Album", TrackNumber: 1, TrackTotal: 2},
		{Path: "tmp_downloads/job/missing.mp3", Title: "Missing", Artist: "Artist", Album: "Album", TrackNumber: 2, TrackTotal: 2},
	}})
	var result tageditor.BatchSaveResponse
	env.DecodeJSON(resp, &result)
	if result.Success || len(result.TrackResults) != 2 || result.TrackResults[0].Status != "moved" || result.TrackResults[1].Status == "moved" {
		t.Fatalf("expected partial batch: %+v", result)
	}
	assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE file_path=? AND title='Ready'", result.TrackResults[0].DestinationPath)
	assertSQLCount(t, env, 0, "SELECT count(*) FROM library_index_pending")
	assertSQLCount(t, env, 1, "SELECT count(*) FROM albums WHERE present_tracks_count=1 AND total_tracks=2")
	assertScanUnchanged(t, env, 1)
}
