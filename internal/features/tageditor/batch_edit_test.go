package tageditor_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/features/tageditor"
	"music-manager/internal/id3"
	"music-manager/internal/services/scanner"
)

func testCover(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 220, A: 255})
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBatchEditTags_InPlacePartialAndCover(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	first := "Artist/Album/01.mp3"
	second := "Artist/Album/02.mp3"
	third := "Artist/Album/03.mp3"
	firstAbs := env.CreateDummyMP3WithTags(first, id3.TrackTags{Title: "Original", Artist: "Artist", Album: "Album"}, nil)
	env.CreateDummyMP3WithTags(second, id3.TrackTags{Title: "Original 2", Artist: "Artist", Album: "Album"}, nil)
	thirdAbs := env.CreateDummyMP3WithTags(third, id3.TrackTags{Title: "Untouched", Artist: "Artist", Album: "Album"}, nil)
	if n, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox).ScanAll(t.Context()); err != nil || n != 3 {
		t.Fatalf("initial scan: count=%d err=%v", n, err)
	}
	request := tageditor.BatchEditRequest{Tracks: []id3.TrackTags{
		{Path: first, Title: "Edited", Artist: "Artist\x00Guest", Album: "Album", TrackNumber: 1},
		{Path: "Artist/Album/missing.mp3", Title: "Missing"},
	}, Cover: &tageditor.BatchEditCover{Scope: "tracks", Base64: base64.StdEncoding.EncodeToString(testCover(t))}}
	response := env.PostJSON("/tags/batch-edit", request)
	if response.StatusCode != http.StatusMultiStatus {
		t.Fatalf("expected 207, got %d: %s", response.StatusCode, env.ReadBody(response))
	}
	var result tageditor.BatchEditResponse
	env.DecodeJSON(response, &result)
	if result.Success || len(result.TrackResults) != 2 || result.TrackResults[0].Status != "saved" || result.TrackResults[1].Status != "failed" {
		t.Fatalf("partial result incorrect: %+v", result)
	}
	if _, err := safefs.Stat(firstAbs); err != nil {
		t.Fatalf("track moved: %v", err)
	}
	got, err := id3.ReadTags(firstAbs, first)
	if err != nil || got.Title != "Edited" || !strings.Contains(got.Artist, "Guest") || !strings.Contains(got.Artist, "Artist") {
		t.Fatalf("saved tags: %+v, %v", got, err)
	}
	cover, err := id3.ReadCover(firstAbs)
	if err != nil || cover == nil || len(cover.Data) == 0 {
		t.Fatalf("APIC missing: %v", err)
	}
	if _, err := safefs.ReadFile(filepath.Join(filepath.Dir(firstAbs), "01.jpg")); err != nil {
		t.Fatalf("sidecar missing: %v", err)
	}
	untouched, err := id3.ReadTags(thirdAbs, third)
	if err != nil || untouched.Title != "Untouched" {
		t.Fatalf("unselected track changed: %+v, %v", untouched, err)
	}
	if _, err := safefs.Stat(filepath.Join(filepath.Dir(firstAbs), "cover.jpg")); !os.IsNotExist(err) {
		t.Fatalf("track scope changed release cover: %v", err)
	}
	assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE file_path=? AND title='Edited'", first)
	assertSQLCount(t, env, 1, "SELECT count(*) FROM tracks WHERE file_path=? AND title='Untouched'", third)
	assertScanUnchanged(t, env, 3)
}

func TestBatchEditTags_ReleaseAndValidation(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	first := "Album/01.mp3"
	second := "Album/02.mp3"
	a := env.CreateDummyMP3(first, "First", "Artist", "Album")
	b := env.CreateDummyMP3(second, "Second", "Artist", "Album")
	cover := base64.StdEncoding.EncodeToString(testCover(t))
	request := tageditor.BatchEditRequest{Tracks: []id3.TrackTags{{Path: first, Title: "First"}}, Cover: &tageditor.BatchEditCover{Scope: "release", Base64: cover}}
	if response := env.PostJSON("/api/tags/batch-edit", request); response.StatusCode != http.StatusBadRequest {
		t.Fatalf("partial release expected 400, got %d: %s", response.StatusCode, env.ReadBody(response))
	}
	request.Tracks = append(request.Tracks, id3.TrackTags{Path: second, Title: "Second"})
	response := env.PostJSON("/api/tags/batch-edit", request)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("release save expected 200, got %d: %s", response.StatusCode, env.ReadBody(response))
	}
	var result tageditor.BatchEditResponse
	env.DecodeJSON(response, &result)
	if !result.Success || result.CoverStatus != "saved" {
		t.Fatalf("release result: %+v", result)
	}
	for _, path := range []string{a, b} {
		if got, err := id3.ReadCover(path); err != nil || got == nil {
			t.Fatalf("APIC %s: %v", path, err)
		}
	}
	if _, err := safefs.ReadFile(filepath.Join(filepath.Dir(a), "cover.jpg")); err != nil {
		t.Fatal(err)
	}
	for _, sidecar := range []string{"01.jpg", "02.jpg"} {
		if _, err := safefs.ReadFile(filepath.Join(filepath.Dir(a), sidecar)); err != nil {
			t.Fatalf("release sidecar %q: %v", sidecar, err)
		}
	}
	for _, path := range []string{"../outside.mp3", "Album/%2e%2e/../../../outside.mp3", "Album/\x00.mp3"} {
		request.Cover = nil
		request.Tracks = []id3.TrackTags{{Path: path, Title: "Blocked"}}
		resp := env.PostJSON("/tags/batch-edit", request)
		if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%q: expected rejection, got %d", path, resp.StatusCode)
		}
	}
	request.Tracks = []id3.TrackTags{{Path: first, Title: "No cover"}}
	request.Cover = &tageditor.BatchEditCover{Scope: "tracks", URL: "https://example.com/image.jpg"}
	if resp := env.PostJSON("/tags/batch-edit", request); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("SSRF URL expected 400, got %d", resp.StatusCode)
	}
	request.Cover = nil
	request.Tracks = []id3.TrackTags{{Path: first, Title: "First"}, {Path: "Album/./01.mp3", Title: "Duplicate"}}
	if resp := env.PostJSON("/tags/batch-edit", request); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("normalized duplicate expected 400, got %d", resp.StatusCode)
	}
	env.ClearAuth()
	if resp := env.PostJSON("/tags/batch-edit", request); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated expected 401, got %d", resp.StatusCode)
	}
}

func TestTagEditor_LiteralPercentReadPaths(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	for _, rel := range []string{"Percent %25/01.mp3", "Percent %2f/01.mp3"} {
		abs, err := env.MusicSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := safefs.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			t.Fatal(err)
		}
		original := env.CreateDummyMP3("Plain/01.mp3", "Original", "Artist", "Album")
		data, err := safefs.ReadFile(original)
		if err != nil {
			t.Fatal(err)
		}
		if err := safefs.WriteFile(abs, data, 0644); err != nil {
			t.Fatal(err)
		}
		resp := env.Get("/tags?path=" + url.QueryEscape(rel))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("tags %q: %d %s", rel, resp.StatusCode, env.ReadBody(resp))
		}
		resp.Body.Close()
		resp = env.Get("/tags?path=" + url.QueryEscape(filepath.Dir(rel)))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("album tags %q: %d %s", rel, resp.StatusCode, env.ReadBody(resp))
		}
		var directory tageditor.GetTagsResponse
		env.DecodeJSON(resp, &directory)
		if len(directory.Tracks) != 1 || directory.Tracks[0].Path != rel {
			t.Fatalf("album tracks %q: %+v", rel, directory.Tracks)
		}
		resp = env.Get("/tags/cover?path=" + url.QueryEscape(rel))
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("cover %q: expected 404, got %d", rel, resp.StatusCode)
		}
		resp.Body.Close()
		resp = env.PostJSON("/tags", id3.TrackTags{Path: rel, Title: "Literal saved", Artist: "Artist"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("save %q: %d %s", rel, resp.StatusCode, env.ReadBody(resp))
		}
		resp.Body.Close()
		got, err := id3.ReadTags(abs, rel)
		if err != nil || got.Title != "Literal saved" {
			t.Fatalf("literal save %q: %+v, %v", rel, got, err)
		}
	}
}

func TestBatchEditTags_RejectsExternalSymlinkAndPreservesCover(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	rel := "Album/Safe.mp3"
	oldCover := &id3.CoverInfo{MimeType: "image/jpeg", Data: testCover(t)}
	absolute := env.CreateDummyMP3WithTags(rel, id3.TrackTags{Title: "Original", Artist: "Artist"}, oldCover)
	resp := env.PostJSON("/tags/batch-edit", tageditor.BatchEditRequest{Tracks: []id3.TrackTags{{Path: rel, Title: "Edited", Artist: "Artist"}}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save without cover: %d %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	if got, err := id3.ReadCover(absolute); err != nil || got == nil || !bytes.Equal(got.Data, oldCover.Data) {
		t.Fatalf("existing APIC changed: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.mp3")
	if err := os.WriteFile(outside, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	link, err := env.MusicSandbox.Resolve("Album/Link.mp3", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	resp = env.PostJSON("/tags/batch-edit", tageditor.BatchEditRequest{Tracks: []id3.TrackTags{{Path: "Album/Link.mp3", Title: "Blocked"}}})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("symlink expected 403, got %d: %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "secret" {
		t.Fatalf("outside file changed: %q, %v", data, err)
	}
	sidecar := filepath.Join(filepath.Dir(absolute), "Safe.jpg")
	if err := os.Symlink(outside, sidecar); err != nil {
		t.Fatal(err)
	}
	resp = env.PostJSON("/tags/batch-edit", tageditor.BatchEditRequest{
		Tracks: []id3.TrackTags{{Path: rel, Title: "Edited", Artist: "Artist"}},
		Cover:  &tageditor.BatchEditCover{Scope: "tracks", Base64: base64.StdEncoding.EncodeToString(testCover(t))},
	})
	if resp.StatusCode != http.StatusMultiStatus {
		t.Fatalf("sidecar symlink expected 207, got %d: %s", resp.StatusCode, env.ReadBody(resp))
	}
	var result tageditor.BatchEditResponse
	env.DecodeJSON(resp, &result)
	if result.Success || result.TrackResults[0].Status != "failed" {
		t.Fatalf("sidecar result: %+v", result)
	}
	data, err = os.ReadFile(outside)
	if err != nil || string(data) != "secret" {
		t.Fatalf("outside sidecar changed: %q, %v", data, err)
	}
}

func TestBatchEditTags_AllowedCoverURLUsesMock(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	rel := "Album/Song.mp3"
	abs := env.CreateDummyMP3(rel, "Song", "Artist", "Album")
	coverURL := "https://e-cdns-images.dzcdn.net/images/cover/fixture"
	env.MockHTTP.RegisterFixture(coverURL, http.StatusOK, "image/jpeg", testCover(t))
	request := tageditor.BatchEditRequest{
		Tracks: []id3.TrackTags{{Path: rel, Title: "Song", Artist: "Artist", Album: "Album"}},
		Cover:  &tageditor.BatchEditCover{Scope: "tracks", URL: coverURL},
	}
	resp := env.PostJSON("/tags/batch-edit", request)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed cover URL: %d %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	if got, err := id3.ReadCover(abs); err != nil || got == nil {
		t.Fatalf("mocked URL cover not written: %v", err)
	}
}

func TestBatchEditTags_CoverRedirectIsRejected(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	rel := "Album/Song.mp3"
	abs := env.CreateDummyMP3(rel, "Song", "Artist", "Album")
	coverURL := "https://cdn-images.dzcdn.net/images/cover/redirect"
	env.MockHTTP.RegisterHandler(coverURL, func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"http://127.0.0.1/private"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    request,
		}, nil
	})
	resp := env.PostJSON("/tags/batch-edit", tageditor.BatchEditRequest{
		Tracks: []id3.TrackTags{{Path: rel, Title: "Changed"}},
		Cover:  &tageditor.BatchEditCover{Scope: "tracks", URL: coverURL},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("redirect expected 400, got %d: %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	got, err := id3.ReadTags(abs, rel)
	if err != nil || got.Title != "Song" {
		t.Fatalf("preflight changed track: %+v, %v", got, err)
	}
}

func TestBatchEditTags_CoverArtArchiveRedirect(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	rel := "Album/Song.mp3"
	abs := env.CreateDummyMP3(rel, "Song", "Artist", "Album")
	source := "https://coverartarchive.org/release/123/front-500"
	destination := "https://ia801.us.archive.org/cover/fixture.jpg"
	env.MockHTTP.RegisterHandler(source, func(request *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {destination}}, Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
	})
	env.MockHTTP.RegisterFixture(destination, http.StatusOK, "image/jpeg", testCover(t))
	resp := env.PostJSON("/tags/batch-edit", tageditor.BatchEditRequest{
		Tracks: []id3.TrackTags{{Path: rel, Title: "Song", Artist: "Artist", Album: "Album"}},
		Cover:  &tageditor.BatchEditCover{Scope: "tracks", URL: source},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CAA redirect: %d %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	if got, err := id3.ReadCover(abs); err != nil || got == nil {
		t.Fatalf("CAA cover missing: %v", err)
	}
}

func TestBatchEditTags_ConditionalCoverAndPartialAliasContract(t *testing.T) {
	for _, endpoint := range []string{"/tags/batch-edit", "/api/tags/batch-edit"} {
		t.Run(endpoint, func(t *testing.T) {
			env, _ := setupTagEditorTest(t)
			const a = "Album/01.mp3"
			const b = "Album/02.mp3"
			absA := env.CreateDummyMP3(a, "First", "Artist", "Album")
			absB := env.CreateDummyMP3(b, "Second", "Artist", "Album")
			read := func(path string) []byte {
				t.Helper()
				data, err := safefs.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			beforeA, beforeB := read(absA), read(absB)
			encoded := base64.StdEncoding.EncodeToString(testCover(t))
			tracks := []id3.TrackTags{{Path: a, Title: "Edited", Artist: "Artist", Album: "Album"}, {Path: b, Title: "Edited 2", Artist: "Artist", Album: "Album"}}
			for _, invalid := range []*tageditor.BatchEditCover{
				{Scope: "tracks"},
				{Scope: "tracks", Base64: encoded, URL: "https://cdn-images.dzcdn.net/images/cover/fixture"},
				{Scope: "", Base64: encoded},
				{Scope: "invalid", Base64: encoded},
			} {
				resp := env.PostJSON(endpoint, tageditor.BatchEditRequest{Tracks: tracks, Cover: invalid})
				if resp.StatusCode != http.StatusBadRequest {
					t.Fatalf("conditional cover validation: %d %s", resp.StatusCode, env.ReadBody(resp))
				}
				var body map[string]any
				env.DecodeJSON(resp, &body)
				if msg, ok := body["error"].(string); !ok || msg == "" {
					t.Fatalf("required error missing: %+v", body)
				}
				if !bytes.Equal(beforeA, read(absA)) || !bytes.Equal(beforeB, read(absB)) {
					t.Fatal("invalid request changed audio or tags")
				}
			}
			// Failure of only the release sidecar: all selected tags and APICs
			// were saved, but the operation must not report overall success.
			if err := safefs.MkdirAll(filepath.Join(filepath.Dir(absA), "cover.jpg"), 0755); err != nil {
				t.Fatal(err)
			}
			resp := env.PostJSON(endpoint, tageditor.BatchEditRequest{
				Tracks: tracks, Cover: &tageditor.BatchEditCover{Scope: "release", Base64: encoded},
			})
			if resp.StatusCode != http.StatusMultiStatus {
				t.Fatalf("partial shared cover: %d %s", resp.StatusCode, env.ReadBody(resp))
			}
			var raw map[string]any
			env.DecodeJSON(resp, &raw)
			if success, ok := raw["success"].(bool); !ok || success || raw["cover_status"] != "failed" {
				t.Fatalf("partial response incorrectly reported success: %+v", raw)
			}
			if msg, ok := raw["cover_error"].(string); !ok || msg == "" {
				t.Fatalf("missing conditional cover error: %+v", raw)
			}
			results, ok := raw["track_results"].([]any)
			if !ok || len(results) != len(tracks) {
				t.Fatalf("required track_results missing: %+v", raw)
			}
			for i, item := range results {
				row, ok := item.(map[string]any)
				if !ok || row["path"] != tracks[i].Path || row["status"] != "saved" {
					t.Fatalf("unexpected per-track result: %+v", item)
				}
				abs, err := env.MusicSandbox.Resolve(tracks[i].Path, false, sandbox.LiteralPath)
				if err != nil {
					t.Fatal(err)
				}
				got, err := id3.ReadTags(abs, tracks[i].Path)
				if err != nil || got.Title != tracks[i].Title {
					t.Fatalf("saved tags: %+v %v", got, err)
				}
				if cover, err := id3.ReadCover(abs); err != nil || cover == nil || len(cover.Data) == 0 {
					t.Fatalf("saved APIC missing: %v", err)
				}
			}
			if info, err := safefs.Stat(filepath.Join(filepath.Dir(absA), "cover.jpg")); err != nil || !info.IsDir() {
				t.Fatalf("shared sidecar conflict was overwritten: %v", err)
			}
		})
	}
}

func TestBatchEditTags_RemoveCoverPreservesLiveMetadataAndUnselectedMedia(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	const first = "Album/01.mp3"
	const second = "Album/02.mp3"
	art := &id3.CoverInfo{MimeType: "image/jpeg", Data: testCover(t)}
	a := env.CreateDummyMP3WithTags(first, id3.TrackTags{Title: "Fresh title", Artist: "Artist", Album: "Album"}, art)
	b := env.CreateDummyMP3WithTags(second, id3.TrackTags{Title: "Other", Artist: "Artist", Album: "Album"}, art)
	for _, name := range []string{"01.jpg", "02.jpg", "cover.jpg", "01.lrc"} {
		if err := safefs.WriteFile(filepath.Join(filepath.Dir(a), name), []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	selectedBefore, err := safefs.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	framesBefore, err := id3.ReadRawFrames(a)
	if err != nil {
		t.Fatal(err)
	}
	var expectedFrames []id3.RawFrame
	for _, frame := range framesBefore {
		if frame.ID != "APIC" {
			expectedFrames = append(expectedFrames, frame)
		}
	}
	before, err := safefs.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	req := tageditor.BatchEditRequest{
		Tracks: []id3.TrackTags{{Path: first, Title: "Stale title"}},
		Cover: &tageditor.BatchEditCover{Scope: "tracks", Remove: true},
	}
	resp := env.PostJSON("/tags/batch-edit", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remove track cover: %d %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	if got, err := id3.ReadCover(a); err == nil && got != nil {
		t.Fatal("selected APIC remains")
	}
	framesAfter, err := id3.ReadRawFrames(a)
	if err != nil || !reflect.DeepEqual(framesAfter, expectedFrames) {
		t.Fatalf("non-cover ID3 frames changed: %v", err)
	}
	selectedAfter, err := safefs.ReadFile(a)
	if err != nil || len(selectedBefore) != len(selectedAfter) ||
		!bytes.Equal(selectedBefore[len(selectedBefore)-128:], selectedAfter[len(selectedAfter)-128:]) {
		t.Fatalf("selected MP3 audio or tag size changed: %v", err)
	}
	if tags, err := id3.ReadTags(a, first); err != nil || tags.Title != "Fresh title" {
		t.Fatalf("live metadata changed: %+v %v", tags, err)
	}
	if _, err := safefs.Stat(filepath.Join(filepath.Dir(a), "01.jpg")); !os.IsNotExist(err) {
		t.Fatalf("selected sidecar remains: %v", err)
	}
	if got, err := safefs.ReadFile(b); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("unselected audio changed: %v", err)
	}
	for _, name := range []string{"02.jpg", "cover.jpg", "01.lrc"} {
		if got, err := safefs.ReadFile(filepath.Join(filepath.Dir(a), name)); err != nil || string(got) != name {
			t.Fatalf("unselected or non-cover sidecar changed: %q %v", name, err)
		}
	}
	req.Cover.Scope = "release"
	resp = env.PostJSON("/api/tags/batch-edit", req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("incomplete release removal: %d %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	req.Tracks = append(req.Tracks, id3.TrackTags{Path: second})
	resp = env.PostJSON("/api/tags/batch-edit", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remove release covers: %d %s", resp.StatusCode, env.ReadBody(resp))
	}
	resp.Body.Close()
	for _, name := range []string{"02.jpg", "cover.jpg"} {
		if _, err := safefs.Stat(filepath.Join(filepath.Dir(a), name)); !os.IsNotExist(err) {
			t.Fatalf("release sidecar remains %q: %v", name, err)
		}
	}
	if got, err := id3.ReadCover(b); err == nil && got != nil {
		t.Fatal("second APIC remains")
	}
	if got, err := safefs.ReadFile(filepath.Join(filepath.Dir(a), "01.lrc")); err != nil || string(got) != "01.lrc" {
		t.Fatalf("lyrics changed: %v", err)
	}
}


func TestBatchEditTags_CoverSidecarPermissions(t *testing.T) {
	env, _ := setupTagEditorTest(t)
	first := "Album/01.mp3"
	second := "Album/02.mp3"
	firstAbs := env.CreateDummyMP3(first, "First", "Artist", "Album")
	env.CreateDummyMP3(second, "Second", "Artist", "Album")
	if n, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox).ScanAll(t.Context()); err != nil || n != 2 {
		t.Fatalf("initial scan: count=%d err=%v", n, err)
	}

	firstSidecar := filepath.Join(filepath.Dir(firstAbs), "01.jpg")
	if err := safefs.WriteFile(firstSidecar, testCover(t), 0600); err != nil {
		t.Fatal(err)
	}
	if err := safefs.Chmod(firstSidecar, 0640); err != nil {
		t.Fatal(err)
	}

	request := tageditor.BatchEditRequest{
		Tracks: []id3.TrackTags{
			{Path: first, Title: "First", Artist: "Artist", Album: "Album"},
			{Path: second, Title: "Second", Artist: "Artist", Album: "Album"},
		},
		Cover: &tageditor.BatchEditCover{
			Scope:  "tracks",
			Base64: base64.StdEncoding.EncodeToString(testCover(t)),
		},
	}
	response := env.PostJSON("/tags/batch-edit", request)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("cover update expected 200, got %d: %s", response.StatusCode, env.ReadBody(response))
	}
	response.Body.Close()

	for path, want := range map[string]os.FileMode{
		firstSidecar: 0640, // replacement preserves the existing access mode
		filepath.Join(filepath.Dir(firstAbs), "02.jpg"): 0644, // new sidecar matches organizer defaults
	} {
		info, err := safefs.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %04o, want %04o", path, got, want)
		}
	}
}
