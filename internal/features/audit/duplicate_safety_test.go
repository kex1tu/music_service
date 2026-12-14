package audit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/features/audit"
	"music-manager/internal/services/scanner"
)

func TestAudit_AutomaticDuplicateCleanupPreservesRecordingsAndLyrics(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	const keep = "Album/01. Intro"
	const copy = "Album/01. Intro (1)"
	const third = "Album/01. Intro (2)"

	first := env.CreateDummyMP3(keep+".mp3", "Intro", "Artist", "Album")
	second := env.CreateDummyMP3(copy+".mp3", "Intro", "Artist", "Album")
	firstLRC := env.CreateDummyFile(env.MusicSandbox, keep+".lrc", []byte("[00:01] first"))
	secondLRC := env.CreateDummyFile(env.MusicSandbox, copy+".lrc", []byte("[00:02] second"))

	audio, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	different := append([]byte(nil), audio...)
	different[len(different)-1] ^= 1
	if err := os.WriteFile(second, different, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}

	fix := func(endpoint string, payload any, deleted, review int) {
		t.Helper()
		resp := env.PostJSON(endpoint, payload)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("unexpected status %d: %s", resp.StatusCode, env.ReadBody(resp))
		}
		var result audit.FixDuplicatesResponse
		env.DecodeJSON(resp, &result)
		if !result.Success || result.DeletedCount != deleted || result.ReviewGroups != review {
			t.Fatalf("unexpected cleanup result: %+v", result)
		}
	}
	requirePresent := func(paths ...string) {
		t.Helper()
		for _, path := range paths {
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("%s must remain: %v", path, err)
			}
		}
	}
	fix("/files/audit/duplicates/fix-all", nil, 0, 1)
	requirePresent(first, second, firstLRC, secondLRC)

	// Even identical MP3s stay together if any pair of sidecars conflicts.
	if err := os.WriteFile(second, audio, 0644); err != nil {
		t.Fatal(err)
	}
	thirdAudio := env.CreateDummyMP3(third+".mp3", "Intro", "Artist", "Album")
	thirdText := env.CreateDummyFile(env.MusicSandbox, third+".txt", []byte("only plain lyrics"))
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	group := audit.FixDuplicatesRequest{GroupKey: "Album::intro"}
	fix("/files/audit/duplicates/fix", group, 0, 1)
	requirePresent(first, second, firstLRC, secondLRC, thirdAudio, thirdText)

	if err := os.WriteFile(secondLRC, []byte("[00:01] first"), 0644); err != nil {
		t.Fatal(err)
	}
	fix("/files/audit/duplicates/fix", group, 2, 0)
	requirePresent(first, firstLRC)
	for _, path := range []string{second, secondLRC, thirdAudio, thirdText} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone: %v", path, err)
		}
	}
	merged, err := os.ReadFile(strings.TrimSuffix(first, ".mp3") + ".txt")
	if err != nil || string(merged) != "only plain lyrics" {
		t.Fatalf("unique text was not preserved: %q, %v", merged, err)
	}
}

func TestAudit_ExplicitDuplicateResolutionRequiresCurrentGroupButAllowsDifferentFiles(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	const keep = "Album/01. Intro.mp3"
	const copy = "Album/01. Intro (1).mp3"
	const other = "Album/02. Other.mp3"
	keepFile := env.CreateDummyMP3(keep, "Intro", "Artist", "Album")
	copyFile := env.CreateDummyMP3(copy, "Intro", "Artist", "Album")
	otherFile := env.CreateDummyMP3(other, "Other", "Artist", "Album")
	keepText := env.CreateDummyFile(env.MusicSandbox, "Album/01. Intro.lrc", []byte("first text"))
	copyText := env.CreateDummyFile(env.MusicSandbox, "Album/01. Intro (1).lrc", []byte("different text"))
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	const group = "Album::intro"
	checked := func(path string) string {
		t.Helper()
		rel, err := env.MusicSandbox.ToRelative(path)
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := env.MusicSandbox.Resolve(rel, false)
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	resolve := func(key, survivor string, deleted ...string) audit.FixDuplicatesResponse {
		t.Helper()
		resp := env.PostJSON("/api/audit/duplicates/resolve", audit.ResolveDuplicatesRequest{
			GroupKey: key, KeepPath: survivor, PathsToDelete: deleted,
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("resolve status %d: %s", resp.StatusCode, env.ReadBody(resp))
		}
		var result audit.FixDuplicatesResponse
		env.DecodeJSON(resp, &result)
		return result
	}
	assertPresent := func(paths ...string) {
		t.Helper()
		for _, path := range paths {
			if _, err := os.Stat(checked(path)); err != nil {
				t.Fatalf("file must remain %s: %v", path, err)
			}
		}
	}
	for _, req := range []struct {
		key, survivor string
		delete        []string
	}{
		{"wrong-group", keep, []string{copy}},
		{group, other, []string{copy}},
		{group, keep, []string{other}},
		{group, keep, []string{copy, copy}},
		{group, keep, []string{keep}},
	} {
		result := resolve(req.key, req.survivor, req.delete...)
		if result.Success || result.DeletedCount != 0 || len(result.Errors) == 0 {
			t.Fatalf("invalid selection accepted: %+v", result)
		}
		assertPresent(keepFile, copyFile, otherFile, keepText, copyText)
	}
	for _, req := range []audit.FixDuplicatesRequest{
		{GroupKey: "wrong-group", PathsToDelete: []string{copy}},
		{PathsToDelete: []string{other}},
		{GroupKey: group, PathsToDelete: []string{keep, copy}},
	} {
		resp := env.PostJSON("/api/audit/duplicates/fix", req)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("fix status %d: %s", resp.StatusCode, env.ReadBody(resp))
		}
		var result audit.FixDuplicatesResponse
		env.DecodeJSON(resp, &result)
		if result.Success || result.DeletedCount != 0 || len(result.Errors) == 0 {
			t.Fatalf("invalid explicit deletion accepted: %+v", result)
		}
		assertPresent(keepFile, copyFile, otherFile, keepText, copyText)
	}

	// The legacy group-only endpoint must reject a stale group key rather than report a no-op success.
	stale := env.PostJSON("/duplicates/fix", audit.FixDuplicatesRequest{GroupKey: "wrong-group"})
	if stale.StatusCode != http.StatusOK {
		t.Fatalf("legacy fix status %d: %s", stale.StatusCode, env.ReadBody(stale))
	}
	var staleResult audit.FixDuplicatesResponse
	env.DecodeJSON(stale, &staleResult)
	if staleResult.Success || staleResult.DeletedCount != 0 || len(staleResult.Errors) == 0 {
		t.Fatalf("legacy endpoint accepted a stale group: %+v", staleResult)
	}
	assertPresent(keepFile, copyFile, otherFile, keepText, copyText)

	// Legacy automatic/selected merge remains conservative.
	resp := env.PostJSON("/api/audit/duplicates/fix", audit.FixDuplicatesRequest{GroupKey: group, PathsToDelete: []string{copy}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fix status %d: %s", resp.StatusCode, env.ReadBody(resp))
	}
	var explicit audit.FixDuplicatesResponse
	env.DecodeJSON(resp, &explicit)
	if explicit.DeletedCount != 0 || explicit.ReviewGroups != 1 {
		t.Fatalf("legacy fix must preserve different lyrics: %+v", explicit)
	}
	assertPresent(keepFile, copyFile, keepText, copyText)

	audio, err := os.ReadFile(checked(copyFile))
	if err != nil {
		t.Fatal(err)
	}
	audio[len(audio)-1] ^= 1
	if err := os.WriteFile(checked(copyFile), audio, 0644); err != nil {
		t.Fatal(err)
	}
	keepTXT := env.CreateDummyFile(env.MusicSandbox, "Album/01. Intro.txt", []byte("keep"))
	copyTXT := env.CreateDummyFile(env.MusicSandbox, "Album/01. Intro (1).txt", []byte("delete"))
	var before audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &before)
	result := resolve(group, keep, copy)
	if !result.Success || result.DeletedCount != 1 || result.DeletedFiles[0] != copy || len(result.Warnings) < 3 {
		t.Fatalf("confirmed deletion must remove differing content and report warnings: %+v", result)
	}
	assertPresent(keepFile, keepText, keepTXT, otherFile)
	for _, path := range []string{copyFile, copyText, copyTXT} {
		if _, err := os.Stat(checked(path)); !os.IsNotExist(err) {
			t.Fatalf("selected file should be absent %s: %v", path, err)
		}
	}
	var count int
	if err := env.DB.Conn().QueryRow("SELECT COUNT(*) FROM tracks WHERE file_path = ?", copy).Scan(&count); err != nil || count != 0 {
		t.Fatalf("deleted track remained indexed: %d, %v", count, err)
	}
	var after audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &after)
	if before.DuplicatesCount != 1 || after.DuplicatesCount != 0 || after.TotalTracks != before.TotalTracks-1 {
		t.Fatalf("summary did not refresh: before=%+v after=%+v", before, after)
	}
	var groups audit.DuplicatesResponse
	env.DecodeJSON(env.Get("/api/audit/duplicates"), &groups)
	if groups.TotalDuplicateFiles != 0 || len(groups.Groups) != 0 {
		t.Fatalf("deleted group still visible: %+v", groups)
	}
}

func TestAudit_ResolveDuplicatesPreservesLiteralPercentPaths(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	env.CreateDummyMP3("seed.mp3", "Intro", "Artist", "Album")
	seed, err := env.MusicSandbox.Resolve("seed.mp3", false, sandbox.LiteralPath)
	if err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile(seed)
	if err != nil {
		t.Fatal(err)
	}
	create := func(rel string, data []byte) string {
		t.Helper()
		dir, err := env.MusicSandbox.Resolve(filepath.Dir(rel), true, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		full, err := env.MusicSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0644); err != nil {
			t.Fatal(err)
		}
		return full
	}
	const keep = "Album %25/01. Intro.mp3"
	const copy = "Album %25/01. Intro (1).mp3"
	const otherKeep = "Album %/01. Intro.mp3"
	const otherCopy = "Album %/01. Intro (1).mp3"
	create(keep, audio)
	create(copy, audio)
	create(otherKeep, audio)
	create(otherCopy, audio)
	create("Album %25/01. Intro.lrc", []byte("text from percent-25"))
	create("Album %25/01. Intro (1).lrc", []byte("text from percent-25"))
	create("Album %/01. Intro.lrc", []byte("text from percent"))
	create("Album %/01. Intro (1).lrc", []byte("text from percent"))
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	resp := env.PostJSON("/api/audit/duplicates/resolve", audit.ResolveDuplicatesRequest{
		GroupKey: "Album %25::intro", KeepPath: keep, PathsToDelete: []string{copy},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve status %d: %s", resp.StatusCode, env.ReadBody(resp))
	}
	var result audit.FixDuplicatesResponse
	env.DecodeJSON(resp, &result)
	if !result.Success || result.DeletedCount != 1 || result.DeletedFiles[0] != copy {
		t.Fatalf("literal percent group was not resolved: %+v", result)
	}
	for _, rel := range []string{keep, otherKeep, otherCopy, "Album %25/01. Intro.lrc", "Album %/01. Intro.lrc", "Album %/01. Intro (1).lrc"} {
		full, err := env.MusicSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(full); err != nil {
			t.Fatalf("literal file must remain %s: %v", rel, err)
		}
	}
	for _, rel := range []string{copy, "Album %25/01. Intro (1).lrc"} {
		full, err := env.MusicSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(full); !os.IsNotExist(err) {
			t.Fatalf("selected copy should be removed %s: %v", rel, err)
		}
	}
}

// Concurrent requests for the same current group must serialize: exactly one
// request can remove the selected copy, and later requests must reject the stale group.
func TestAudit_ConcurrentDuplicateResolutionDeletesOnlyOnce(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	const keep = "Album/01. Intro.mp3"
	const copy = "Album/01. Intro (1).mp3"
	keepFile := env.CreateDummyMP3(keep, "Intro", "Artist", "Album")
	copyFile := env.CreateDummyMP3(copy, "Intro", "Artist", "Album")
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}

	const requests = 8
	if env.Server == nil {
		t.Fatal("audit test server is not mounted")
	}
	payload, err := json.Marshal(audit.ResolveDuplicatesRequest{
		GroupKey: "Album::intro", KeepPath: keep, PathsToDelete: []string{copy},
	})
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		result audit.FixDuplicatesResponse
		status int
		err    error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, requests)
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req := env.NewRequest(http.MethodPost, "/api/audit/duplicates/resolve", bytes.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			resp, err := env.Client.Do(req)
			if err != nil {
				outcomes <- outcome{err: err}
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				outcomes <- outcome{status: resp.StatusCode}
				return
			}
			var result audit.FixDuplicatesResponse
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				outcomes <- outcome{err: err}
				return
			}
			outcomes <- outcome{result: result, status: resp.StatusCode}
		}()
	}
	close(start)
	wg.Wait()
	close(outcomes)

	successes, deleted := 0, 0
	for outcome := range outcomes {
		if outcome.err != nil {
			t.Errorf("concurrent resolve request failed: %v", outcome.err)
			continue
		}
		if outcome.status != http.StatusOK {
			t.Errorf("unexpected concurrent resolve status: %d", outcome.status)
			continue
		}
		if outcome.result.Success {
			successes++
		} else if len(outcome.result.Errors) == 0 {
			t.Errorf("rejected concurrent resolve did not report an error")
		}
		deleted += outcome.result.DeletedCount
	}
	if successes != 1 || deleted != 1 {
		t.Fatalf("concurrent resolve should delete once: successes=%d deleted=%d", successes, deleted)
	}
	if _, err := os.Stat(keepFile); err != nil {
		t.Fatalf("surviving file is missing: %v", err)
	}
	if _, err := os.Stat(copyFile); !os.IsNotExist(err) {
		t.Fatalf("selected duplicate should be removed: %v", err)
	}
}

func TestAudit_LegacyFixRejectsExplicitEmptySelection(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	first := env.CreateDummyMP3("Album/Intro.mp3", "Intro", "Artist", "Album")
	second := env.CreateDummyMP3("Album/Intro (1).mp3", "Intro", "Artist", "Album")
	audio, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, audio, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, payload := range []any{
		map[string]any{"group_key": "Album::intro", "paths_to_delete": []string{}},
		map[string]any{"group_key": "Album::intro", "paths_to_delete": nil},
		audit.FixDuplicatesRequest{GroupKey: "Album::intro", PathsToDelete: []string{}},
	} {
		resp := env.PostJSON("/files/audit/duplicates/fix", payload)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("unexpected status: %d", resp.StatusCode)
		}
		var result audit.FixDuplicatesResponse
		env.DecodeJSON(resp, &result)
		if result.Success || result.DeletedCount != 0 || len(result.Errors) == 0 {
			t.Fatalf("empty selection accepted: %+v", result)
		}
		for _, path := range []string{first, second} {
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("file lost: %s: %v", path, err)
			}
		}
	}
}

// Explicit deletion also removes a shared same-stem lyric while retaining
// the other physical MP3 and refreshing its index.
func TestAudit_ExplicitDuplicateDeletesSharedLyrics(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	const keep = "Album/Song.mp3"
	const copy = "Album/Song.MP3"
	keepFile := env.CreateDummyMP3(keep, "Song", "Artist", "Album")
	copyFile := env.CreateDummyMP3(copy, "Song", "Artist", "Album")
	lyric := env.CreateDummyFile(env.MusicSandbox, "Album/Song.lrc", []byte("[00:01] shared"))
	if _, err := scanner.NewScanner(env.MusicSandbox, env.DB, nil).ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	resp := env.PostJSON("/api/audit/duplicates/resolve", audit.ResolveDuplicatesRequest{
		GroupKey: "Album::song", KeepPath: keep, PathsToDelete: []string{copy},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve status %d: %s", resp.StatusCode, env.ReadBody(resp))
	}
	var result audit.FixDuplicatesResponse
	env.DecodeJSON(resp, &result)
	if !result.Success || result.DeletedCount != 1 || len(result.Warnings) == 0 {
		t.Fatalf("shared lyrics deletion: %+v", result)
	}
	if _, err := os.Stat(keepFile); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{copyFile, lyric} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("selected file still present: %s, %v", path, err)
		}
	}
	var status string
	if err := env.DB.Conn().QueryRow("SELECT lyrics_status FROM tracks WHERE file_path = ?", keep).Scan(&status); err != nil || status != "none" {
		t.Fatalf("surviving track lyrics index not refreshed: %q, %v", status, err)
	}
}
