package audit_test

import (
	"bytes"
	"context"
	"music-manager/internal/db"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/core/auth"
	"music-manager/internal/features/audit"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
	"music-manager/internal/services/scanner"
	"music-manager/internal/testkit"
)

type mockBackfillStarter struct {
	jobID string
	calls []string
}

func (m *mockBackfillStarter) CreateBackfillJob(
	ctx context.Context,
	targetAlbumPath, albumTitle, artistName, deezerAlbumID string,
	trackURLs []string,
	trackNumbers []int,
	positions ...db.BackfillSelection,
) (string, error) {
	m.calls = append(m.calls, albumTitle)
	return m.jobID, nil
}

type mockJobStarter struct {
	jobID string
	calls []string
}

func (m *mockJobStarter) CreateJob(ctx context.Context, rawURL, source string) (string, error) {
	m.calls = append(m.calls, rawURL)
	return m.jobID, nil
}

func setupAuditTest(t *testing.T) (*testkit.TestEnv, *audit.Module, *mockBackfillStarter) {
	t.Helper()
	env := testkit.NewEnv(t)

	mockBackfill := &mockBackfillStarter{
		jobID: "backfill-job-12345",
	}
	mockJob := &mockJobStarter{
		jobID: "standard-job-12345",
	}

	orgSvc := organizer.NewService(env.MusicSandbox, env.TmpSandbox)
	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	repo := audit.NewRepository(env.DB.Conn())

	svc := audit.NewService(audit.ServiceConfig{
		MusicSandbox:    env.MusicSandbox,
		TmpSandbox:      env.TmpSandbox,
		Repo:            repo,
		DB:              env.DB.Conn(),
		JobStarter:      mockJob,
		BackfillStarter: mockBackfill,
		Organizer:       orgSvc,
		Scanner:         scannerSvc,
	})

	mod := audit.NewModule(svc)

	r := chi.NewRouter()
	authMiddleware := auth.DatabaseMiddleware(env.SecretKey, env.Accounts)

	r.Group(func(r chi.Router) {
		r.Use(authMiddleware)
		mod.RegisterRoutes(r)
	})

	env.Mount(r)
	env.SetAuthUser("admin")

	return env, mod, mockBackfill
}

func TestAudit_UnauthorizedAccess(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	env.ClearAuth()

	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/files/audit/summary"},
		{http.MethodGet, "/api/audit/summary"},
		{http.MethodGet, "/files/audit/duplicates"},
		{http.MethodGet, "/duplicates"},
		{http.MethodGet, "/files/audit/tag-issues"},
		{http.MethodGet, "/tags/audit"},
		{http.MethodPost, "/files/audit/fix-all-paths"},
	}

	for _, ep := range endpoints {
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			req := env.NewRequest(ep.method, ep.path, nil)
			resp := env.Do(req)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("expected 401 Unauthorized for %s, got %d", ep.path, resp.StatusCode)
			}
		})
	}
}

func TestAudit_SummaryAndGoldenSnapshot(t *testing.T) {
	env, _, _ := setupAuditTest(t)

	env.CreateDummyMP3("Album 1 - Artist A/01. Track One.mp3", "Track One", "Artist A", "Album 1")
	env.CreateDummyMP3("Album 2 - Artist B/01. Track Two.mp3", "Track Two", "Artist B", "Album 2")

	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	_, err := scannerSvc.ScanAll(context.Background())
	if err != nil {
		t.Fatalf("failed to scan music files: %v", err)
	}

	resp := env.Get("/files/audit/summary")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	body := env.ReadBody(resp)

	var summary audit.AuditSummaryResponse
	env.DecodeJSON(env.Get("/files/audit/summary"), &summary)

	if summary.TotalTracks != 2 {
		t.Fatalf("expected 2 tracks, got %d", summary.TotalTracks)
	}
	if summary.TotalAlbums != 2 {
		t.Fatalf("expected 2 albums, got %d", summary.TotalAlbums)
	}

	env.AssertGoldenJSON(body, "testdata/audit_summary.golden.json")

	aliasResp := env.Get("/api/audit/summary")
	if aliasResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on alias, got %d", aliasResp.StatusCode)
	}
	aliasBody := env.ReadBody(aliasResp)
	if string(body) != string(aliasBody) {
		t.Fatalf("expected alias response to match canonical response exactly")
	}
}

func TestAudit_Duplicates_DetectionAndResolution(t *testing.T) {
	env, _, _ := setupAuditTest(t)

	env.CreateDummyMP3("Artist A/Album 1/01. Hit Song.mp3", "Hit Song", "Artist A", "Album 1")
	env.CreateDummyMP3("Artist A/Album 1/01. Hit Song (1).mp3", "Hit Song", "Artist A", "Album 1")

	env.CreateDummyFile(env.MusicSandbox, "Artist A/Album 1/01. Hit Song (1).lrc", []byte("[00:01.00] Duplicate lyrics"))

	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	_, _ = scannerSvc.ScanAll(context.Background())

	resp := env.Get("/files/audit/duplicates")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var dupResp audit.DuplicatesResponse
	env.DecodeJSON(resp, &dupResp)

	if dupResp.TotalDuplicateFiles < 1 {
		t.Fatalf("expected at least 1 duplicate file, got %d", dupResp.TotalDuplicateFiles)
	}
	if len(dupResp.Groups) == 0 {
		t.Fatal("expected non-empty duplicate groups")
	}

	aliasResp := env.Get("/duplicates")
	if aliasResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on /duplicates alias, got %d", aliasResp.StatusCode)
	}

	toDelete := "Artist A/Album 1/01. Hit Song (1).mp3"
	fixReq := audit.FixDuplicatesRequest{
		GroupKey:      dupResp.Groups[0].Key,
		AlbumPath:     "Artist A/Album 1",
		PathsToDelete: []string{toDelete},
	}

	fixResp := env.PostJSON("/files/audit/duplicates/fix", fixReq)
	if fixResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on fix, got %d", fixResp.StatusCode)
	}

	var fixResult audit.FixDuplicatesResponse
	env.DecodeJSON(fixResp, &fixResult)

	if !fixResult.Success {
		t.Fatalf("expected success: true, errors: %v", fixResult.Errors)
	}
	if fixResult.DeletedCount != 1 {
		t.Fatalf("expected 1 deleted file, got %d", fixResult.DeletedCount)
	}

	absDeleted, _ := env.MusicSandbox.Resolve(toDelete, false)
	if _, err := os.Stat(absDeleted); !os.IsNotExist(err) {
		t.Fatalf("expected duplicate MP3 file to be deleted: %s", absDeleted)
	}

	absLrc := strings.TrimSuffix(absDeleted, ".mp3") + ".lrc"
	if _, err := os.Stat(absLrc); !os.IsNotExist(err) {
		t.Fatalf("expected companion .lrc file to be deleted: %s", absLrc)
	}

	absKeep, _ := env.MusicSandbox.Resolve("Artist A/Album 1/01. Hit Song.mp3", false)
	if _, err := os.Stat(absKeep); err != nil {
		t.Fatalf("expected canonical file to remain: %s", absKeep)
	}
}

func TestAudit_Duplicates_FixAll(t *testing.T) {
	env, _, _ := setupAuditTest(t)

	env.CreateDummyMP3("Artist A/Album 1/01. Anthem.mp3", "Anthem", "Artist A", "Album 1")
	env.CreateDummyMP3("Artist A/Album 1/01. Anthem (1).mp3", "Anthem", "Artist A", "Album 1")

	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	_, _ = scannerSvc.ScanAll(context.Background())

	fixAllResp := env.PostJSON("/files/audit/duplicates/fix-all", nil)
	if fixAllResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on fix-all, got %d", fixAllResp.StatusCode)
	}

	var fixResult audit.FixDuplicatesResponse
	env.DecodeJSON(fixAllResp, &fixResult)

	if !fixResult.Success {
		t.Fatalf("expected success: true, errors: %v", fixResult.Errors)
	}
	if fixResult.DeletedCount != 1 {
		t.Fatalf("expected 1 deleted file, got %d", fixResult.DeletedCount)
	}

	canonicalAbs, _ := env.MusicSandbox.Resolve("Artist A/Album 1/01. Anthem.mp3", false)
	if _, err := os.Stat(canonicalAbs); err != nil {
		t.Fatalf("expected canonical file to remain: %s", canonicalAbs)
	}
	dupAbs, _ := env.MusicSandbox.Resolve("Artist A/Album 1/01. Anthem (1).mp3", false)
	if _, err := os.Stat(dupAbs); !os.IsNotExist(err) {
		t.Fatalf("expected duplicate file to be removed: %s", dupAbs)
	}
}

func TestAudit_TagIssues_DetectionAndSafeAutofix(t *testing.T) {
	env, _, _ := setupAuditTest(t)

	relPath := "Artist/Album/01. Dirty Song [Official Video] (Lyrics).mp3"
	env.CreateDummyMP3(relPath, "01. Dirty Song [Official Video] (Lyrics)", "Artist", "Album")

	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	_, _ = scannerSvc.ScanAll(context.Background())

	resp := env.Get("/files/audit/tag-issues")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var issuesResp audit.TagIssuesResponse
	env.DecodeJSON(resp, &issuesResp)

	if issuesResp.TotalCount == 0 {
		t.Fatal("expected tag issues to be detected")
	}

	fixSafeResp := env.PostJSON("/files/audit/tag-issues/fix-safe", nil)
	if fixSafeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on fix-safe, got %d", fixSafeResp.StatusCode)
	}

	var batchFix audit.FixBatchResponse
	env.DecodeJSON(fixSafeResp, &batchFix)

	if !batchFix.Success {
		t.Fatalf("expected success: true, errors: %v", batchFix.Errors)
	}
	if batchFix.FixedCount < 1 {
		t.Fatalf("expected at least 1 file fixed, got %d", batchFix.FixedCount)
	}

	absPath, _ := env.MusicSandbox.Resolve(relPath, false)
	tags, err := id3.ReadTags(absPath, relPath)
	if err != nil {
		t.Fatalf("failed to read updated tags: %v", err)
	}

	if tags.Title != "Dirty Song" {
		t.Fatalf("expected title 'Dirty Song', got %q", tags.Title)
	}
}

func TestAudit_PathTraversalRejection(t *testing.T) {
	env, _, _ := setupAuditTest(t)

	// 1. POST /files/audit/fix-path with path traversal
	fixReq := audit.FixPathRequest{
		Path: "../../etc/passwd",
	}
	resp := env.PostJSON("/files/audit/fix-path", fixReq)
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 403 or 404 for path traversal in fix-path, got %d", resp.StatusCode)
	}

	// 2. POST /files/audit/tag-issues/fix with traversal
	tagReq := audit.FixTagIssueRequest{
		Path:  "../../../etc/shadow",
		Title: "Hacked",
	}
	tagResp := env.PostJSON("/files/audit/tag-issues/fix", tagReq)
	if tagResp.StatusCode != http.StatusForbidden && tagResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 403 or 404 for path traversal in tag fix, got %d", tagResp.StatusCode)
	}
}

func TestAudit_InvalidPaths_Fix(t *testing.T) {
	env, _, _ := setupAuditTest(t)

	relPath := "Downloads/01. Favorite Song.mp3"
	env.CreateDummyMP3(relPath, "Favorite Song", "The Artist", "Great Album")

	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	_, _ = scannerSvc.ScanAll(context.Background())

	// Mark as invalid path in database
	expectedTarget := filepath.Join("Great Album - The Artist", "01. Favorite Song.mp3")
	_, err := env.DB.Conn().Exec("UPDATE tracks SET is_path_valid = 0, suggested_path = ?, path_violation_reason = 'non_canonical' WHERE file_path = ?", filepath.ToSlash(expectedTarget), relPath)
	if err != nil {
		t.Fatalf("failed to setup invalid path in db: %v", err)
	}

	resp := env.Get("/files/audit/invalid-paths")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var invalidPaths []audit.InvalidPathItem
	env.DecodeJSON(resp, &invalidPaths)

	if len(invalidPaths) == 0 {
		t.Fatal("expected invalid path to be found")
	}

	fixReq := audit.FixPathRequest{
		Path:      relPath,
		Overwrite: true,
	}
	fixResp := env.PostJSON("/files/audit/fix-path", fixReq)
	if fixResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", fixResp.StatusCode)
	}

	var fixRes audit.FixPathResponse
	env.DecodeJSON(fixResp, &fixRes)

	if !fixRes.Success {
		t.Fatalf("expected success: true")
	}

	if fixRes.TargetPath != filepath.ToSlash(expectedTarget) {
		t.Fatalf("expected target path %q, got %q", expectedTarget, fixRes.TargetPath)
	}

	oldDirAbs, _ := env.MusicSandbox.Resolve("Downloads", false)
	if _, err := os.Stat(oldDirAbs); !os.IsNotExist(err) {
		t.Fatalf("expected empty old dir to be pruned: %s", oldDirAbs)
	}
}

func TestAudit_IncompleteAlbums_LegacyDownloadMissingRequiresFreshCatalog(t *testing.T) {
	env, _, mockBackfill := setupAuditTest(t)

	env.CreateDummyMP3("Artist/Incomplete Album/01. Track One.mp3", "Track One", "Artist", "Incomplete Album")

	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	_, _ = scannerSvc.ScanAll(context.Background())

	_, _ = env.DB.Conn().Exec("UPDATE albums SET expected_tracks_count = 2, total_tracks = 2, is_complete = 0")

	dzID := "123456"
	req := audit.DownloadMissingRequest{
		Path:          "Artist/Incomplete Album",
		DeezerAlbumID: &dzID,
		TrackNumbers:  []int{2},
	}

	resp := env.PostJSON("/files/audit/incomplete-albums/download-missing", req)
	if resp.StatusCode != http.StatusConflict || len(mockBackfill.calls) != 0 {
		t.Fatalf("unverified legacy selection queued: status=%d calls=%v", resp.StatusCode, mockBackfill.calls)
	}
}


func TestAudit_RetagGenresPreservesOtherAssignmentsAndGuestArtists(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	relPath := "Artist/Album/01. Song.mp3"
	env.CreateDummyMP3(relPath, "Song", "Artist", "Album")
	fullPath, err := env.MusicSandbox.Resolve(relPath, false)
	if err != nil {
		t.Fatal(err)
	}
	tags, err := id3.ReadTags(fullPath, relPath)
	if err != nil {
		t.Fatal(err)
	}
	tags.Artist = "Artist\x00Guest"
	tags.AlbumArtist = "Artist"
	tags.Genre = "Рок\x00Поп\x00Jazz"
	if err := id3.WriteTags(fullPath, *tags, nil); err != nil {
		t.Fatal(err)
	}
	original, err := id3.ReadTags(fullPath, relPath)
	if err != nil {
		t.Fatal(err)
	}
	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := scannerSvc.ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	var before audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &before)
	if before.NonEnGenresCount != 2 {
		t.Fatalf("want two invalid genre assignments, got %d", before.NonEnGenresCount)
	}
	singleURL := "/api/audit/retag-genres?path=" + url.QueryEscape(relPath) + "&current_genre=" + url.QueryEscape("Рок")
	var single audit.RetagGenresResponse
	env.DecodeJSON(env.PostJSON(singleURL, nil), &single)
	if !single.Success || single.UpdatedCount != 1 {
		t.Fatalf("single retag failed: %+v", single)
	}
	if resp := env.PostJSON(singleURL, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale genre selection status: %d", resp.StatusCode)
	}
	var result audit.RetagGenresResponse
	env.DecodeJSON(env.PostJSON("/api/audit/retag-genres", nil), &result)
	if !result.Success || result.UpdatedCount != 1 {
		t.Fatalf("retag failed: %+v", result)
	}
	current, err := id3.ReadTags(fullPath, relPath)
	if err != nil {
		t.Fatal(err)
	}
	genres := make(map[string]bool)
	for _, genre := range id3.ParseGenres(current.Genre) {
		genres[genre] = true
	}
	if len(genres) != 3 || !genres["Rock"] || !genres["Pop"] || !genres["Jazz"] {
		t.Fatalf("genre assignments changed incorrectly: %q", current.Genre)
	}
	if current.Artist != original.Artist || current.AlbumArtist != original.AlbumArtist {
		t.Fatalf("artist assignments changed: %q / %q", current.Artist, current.AlbumArtist)
	}
	var after audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &after)
	if after.NonEnGenresCount != 0 {
		t.Fatalf("stale summary: %+v", after)
	}
}


func TestAuditLiteralPathsAndPartialFix(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	// The generic fixture helper decodes percent escapes, so rename a plain
	// fixture to the literal name before scanning.
	selected := env.CreateDummyMP3("Downloads/plain.mp3", "Selected", "Artist", "Album")
	other := env.CreateDummyMP3("Downloads/100%.mp3", "Unselected", "Artist", "Album")
	literal := filepath.Join(filepath.Dir(selected), "100%25.mp3")
	if err := os.Rename(selected, literal); err != nil {
		t.Fatal(err)
	}
	otherLyrics := strings.TrimSuffix(other, ".mp3") + ".lrc"
	selectedLyrics := strings.TrimSuffix(literal, ".mp3") + ".lrc"
	for path, content := range map[string]string{otherLyrics: "other", selectedLyrics: "selected"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	before, beforeLyrics := read(other), read(otherLyrics)
	rel := "Downloads/100%25.mp3"
	for _, endpoint := range []string{"/files/audit/tag-issues/fix", "/files/audit/tag-issues/apply-catalog"} {
		var proposal audit.TrackCatalogMatchResult
		env.DecodeJSON(env.Get("/api/audit/tag-issues/catalog-match?path="+url.QueryEscape(rel)), &proposal)
		if proposal.TagVersion == "" { t.Fatal("missing tag version") }
		resp := env.PostJSON(endpoint, map[string]any{"path": rel, "title": "Changed", "expected_version": proposal.TagVersion})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status %d", endpoint, resp.StatusCode)
		}
		tags, err := id3.ReadTags(literal, rel)
		if err != nil || tags.Title != "Changed" {
			t.Fatalf("selected tags: %+v %v", tags, err)
		}
		if !bytes.Equal(before, read(other)) || !bytes.Equal(beforeLyrics, read(otherLyrics)) {
			t.Fatal("unselected file or sidecar modified")
		}
	}
	missing := env.CreateDummyMP3("Downloads/missing.mp3", "Missing", "Artist", "Album")
	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := scannerSvc.ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Conn().Exec("UPDATE tracks SET is_path_valid=1"); err != nil {
		t.Fatal(err)
	}
	for path, target := range map[string]string{rel: "Fixed/100%25.mp3", "Downloads/missing.mp3": "Fixed/missing.mp3"} {
		if _, err := env.DB.Conn().Exec("UPDATE tracks SET is_path_valid=0, suggested_path=?, path_violation_reason='non_canonical' WHERE file_path=?", target, path); err != nil {
			t.Fatal(err)
		}
	}
	var report audit.FixAllPathsResponse
	env.DecodeJSON(env.PostJSON("/api/audit/fix-all-paths", nil), &report)
	if report.Success || report.FixedCount != 1 || len(report.Errors) != 1 {
		t.Fatalf("expected partial result: %+v", report)
	}
	if !bytes.Equal(before, read(other)) || !bytes.Equal(beforeLyrics, read(otherLyrics)) {
		t.Fatal("unselected file or sidecar changed by path repair")
	}
	if got := read(filepath.Join(env.MusicSandbox.Root(), "Fixed/100%25.lrc")); string(got) != "selected" {
		t.Fatalf("selected sidecar lost: %q", got)
	}
}


func TestAuditRejectsStaleTagProposal(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	rel := "Artist/Album/01.mp3"
	full := env.CreateDummyMP3(rel, "01. Song [Official Video]", "Artist", "Album")
	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := scannerSvc.ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	var report audit.TagIssuesResponse
	env.DecodeJSON(env.Get("/api/audit/tag-issues?limit=200"), &report)
	if len(report.Issues) != 1 || report.Issues[0].TagVersion == "" {
		t.Fatalf("missing proposal version: %+v", report)
	}
	version := report.Issues[0].TagVersion
	tags, err := id3.ReadTags(full, rel)
	if err != nil {
		t.Fatal(err)
	}
	tags.Artist = "Artist\x00New Guest"
	if err := id3.WriteTags(full, *tags, nil); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"/api/audit/tag-issues/fix", "/api/audit/tag-issues/apply-catalog", "/files/audit/tag-issues/fix", "/files/audit/tag-issues/apply-catalog", "/tags/audit/fix", "/tags/audit/apply-catalog"} {
		resp := env.PostJSON(endpoint, map[string]any{"path": rel, "expected_version": version, "title": "Old proposal", "artist": "Artist"})
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("%s stale proposal status %d", endpoint, resp.StatusCode)
		}
		after, err := os.ReadFile(full)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("stale proposal changed file")
		}
	}
}


func TestAuditExplicitBackfillRequiresFreshCatalog(t *testing.T) {
	env, _, starter := setupAuditTest(t)
	rel := "Artist/Album"
	env.CreateDummyMP3(rel+"/01.mp3", "Track", "Artist", "Album")
	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := scannerSvc.ScanAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := env.DB.Conn().Exec("UPDATE albums SET deezer_id='44', catalog_checked_at=CURRENT_TIMESTAMP, is_complete=0"); err != nil {
		t.Fatal(err)
	}
	albumID := "44"
	req := audit.DownloadMissingRequest{Path: rel, DeezerAlbumID: &albumID, Positions: []db.BackfillSelection{
		{TrackPosition: db.ReleasePosition(1, 2), DeezerID: "442"},
	}}
	// No provider is configured in this fixture: a stale successful
	// catalog snapshot must not be used to queue explicit positions.
	resp := env.PostJSON("/api/audit/incomplete-albums/download-missing", req)
	if resp.StatusCode != http.StatusConflict || len(starter.calls) != 0 {
		t.Fatalf("stale catalog queued: status=%d calls=%v", resp.StatusCode, starter.calls)
	}
}

func TestAuditSearchReturnsOnlyMatchingIndexedMedia(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	const wanted = "Index Album/01. Quartz Meridian.mp3"
	const other = "Other Album/01. Amber Dune.mp3"
	env.CreateDummyMP3(wanted, "Quartz Meridian", "Index Artist", "Index Album")
	env.CreateDummyMP3(other, "Amber Dune", "Other Artist", "Other Album")
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := index.ScanAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"/api/audit/search", "/files/audit/search"} {
		resp := env.Get(endpoint + "?q=" + url.QueryEscape("Quartz Meridian") + "&limit=50")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("search: %d %s", resp.StatusCode, env.ReadBody(resp))
		}
		var result struct {
			Tracks []struct {
				Path  string `json:"path"`
				Title string `json:"title"`
			} `json:"tracks"`
		}
		env.DecodeJSON(resp, &result)
		if len(result.Tracks) != 1 || result.Tracks[0].Path != wanted || result.Tracks[0].Title != "Quartz Meridian" {
			t.Fatalf("unexpected indexed matches: %+v", result.Tracks)
		}
		resp = env.Get(endpoint + "?q=NonexistentFixtureZebra&limit=50")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("negative search: %d %s", resp.StatusCode, env.ReadBody(resp))
		}
		env.DecodeJSON(resp, &result)
		if len(result.Tracks) != 0 {
			t.Fatalf("nonexistent query matched indexed tracks: %+v", result.Tracks)
		}
	}
}

func TestAuditReorganizeMovesRealTracksAndCompanionsAndReconcilesIndex(t *testing.T) {
	env := testkit.NewEnv(t)
	ctx := t.Context()
	index := scanner.NewScanner(env.MusicSandbox, env.DB, nil, env.TmpSandbox)
	org := organizer.NewService(env.MusicSandbox, env.TmpSandbox)
	org.SetTrackChanger(index)
	svc := audit.NewService(audit.ServiceConfig{MusicSandbox: env.MusicSandbox, TmpSandbox: env.TmpSandbox,
		Repo: audit.NewRepository(env.DB.Conn()), DB: env.DB.Conn(), Organizer: org, Scanner: index, TrackIndex: index})
	for _, fixture := range []struct {
		source, title string
		number        int
	}{
		{"Unsorted/first.mp3", "First", 1},
		{"Unsorted/second.mp3", "Second", 2},
	} {
		tags := id3.TrackTags{Title: fixture.title, Artist: "Artist", AlbumArtist: "Artist", Album: "Release", TrackNumber: fixture.number, TrackTotal: 2, DiscNumber: 1}
		full := env.CreateDummyMP3WithTags(fixture.source, tags, nil)
		base := strings.TrimSuffix(full, ".mp3")
		for _, ext := range []string{".lrc", ".jpg"} {
			if err := os.WriteFile(base+ext, []byte(fixture.title+ext), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := index.IndexFile(full, fixture.source); err != nil {
			t.Fatal(err)
		}
		_, target := org.ComputeTargetPath("Artist", "Release", fixture.number, fixture.title, filepath.Base(fixture.source))
		if _, err := env.DB.Conn().ExecContext(ctx, "UPDATE tracks SET is_path_valid=0,suggested_path=?,path_violation_reason='non_canonical' WHERE file_path=?", target, fixture.source); err != nil {
			t.Fatal(err)
		}
	}
	result, err := svc.Reorganize(ctx)
	if err != nil || !result.Success || result.MovedTracks != 2 {
		t.Fatalf("reorganize: %+v %v", result, err)
	}
	for i, title := range []string{"First", "Second"} {
		source := "Unsorted/" + strings.ToLower(title) + ".mp3"
		_, target := org.ComputeTargetPath("Artist", "Release", i+1, title, filepath.Base(source))
		old, err := env.MusicSandbox.Resolve(source, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("old path still exists: %q %v", source, err)
		}
		dest, err := env.MusicSandbox.Resolve(target, false)
		if err != nil {
			t.Fatal(err)
		}
		got, err := id3.ReadTags(dest, target)
		if err != nil || got.Title != title || got.TrackNumber != i+1 {
			t.Fatalf("destination metadata: %+v %v", got, err)
		}
		for _, ext := range []string{".lrc", ".jpg"} {
			data, err := os.ReadFile(strings.TrimSuffix(dest, ".mp3") + ext)
			if err != nil || string(data) != title+ext {
				t.Fatalf("companion %q: %q %v", target, data, err)
			}
			if _, err := os.Stat(strings.TrimSuffix(old, ".mp3") + ext); !os.IsNotExist(err) {
				t.Fatalf("old companion still exists: %v", err)
			}
		}
		var oldCount, newCount int
		if err := env.DB.Conn().QueryRowContext(ctx, "SELECT count(*) FROM tracks WHERE file_path=?", source).Scan(&oldCount); err != nil || oldCount != 0 {
			t.Fatalf("old index entry: %d %v", oldCount, err)
		}
		if err := env.DB.Conn().QueryRowContext(ctx, "SELECT count(*) FROM tracks WHERE file_path=?", target).Scan(&newCount); err != nil || newCount != 1 {
			t.Fatalf("new index entry: %d %v", newCount, err)
		}
	}
}


func TestBackfillEditorAudioIdentitySurvivesRelocationAndRetag(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	albumRel := "Artist/Release"
	jobID := "backfill-job-12345"
	env.CreateDummyMP3WithTags(albumRel+"/01.mp3", id3.TrackTags{Title:"Existing",Artist:"Artist",Album:"Release",AlbumArtist:"Artist",TrackNumber:1}, nil)
	stageRel := jobID + "/converted/02.mp3"
	stageFull := env.CreateDummyFile(env.TmpSandbox, stageRel, []byte("audio-payload-for-backfill-track"))
	if err := id3.WriteTags(stageFull, id3.TrackTags{Title:"Downloaded",Artist:"Artist",Album:"Release",AlbumArtist:"Artist",TrackNumber:2}, nil); err != nil { t.Fatal(err) }
	expectedIdentity, err := id3.AudioIdentity(stageFull)
	if err != nil { t.Fatal(err) }
	readEditorData := func() []struct {
		Path string `json:"path"`
		AudioIdentity string `json:"audio_identity"`
	} {
		t.Helper()
		resp := env.Get("/api/audit/incomplete-albums/editor-data?path=" + url.QueryEscape(albumRel) + "&job_id=" + url.QueryEscape(jobID))
		if resp.StatusCode != http.StatusOK { t.Fatalf("editor data status=%d body=%s",resp.StatusCode,env.ReadBody(resp)) }
		var payload struct { Tracks []struct {
			Path string `json:"path"`
			AudioIdentity string `json:"audio_identity"`
		} `json:"tracks"` }
		env.DecodeJSON(resp,&payload)
		return payload.Tracks
	}
	stagedPath := "tmp_downloads/" + jobID + "/converted/02.mp3"
	firstTracks := readEditorData()
	var stagedIdentity string
	for _, track := range firstTracks { if track.Path==stagedPath { stagedIdentity=track.AudioIdentity } }
	if stagedIdentity=="" || stagedIdentity!=expectedIdentity { t.Fatalf("staged track identity mismatch: got=%q want=%q",stagedIdentity,expectedIdentity) }
	destinationRel := albumRel + "/02.mp3"
	destinationFull, err := env.MusicSandbox.Resolve(destinationRel,false)
	if err != nil { t.Fatal(err) }
	if err := os.Rename(stageFull,destinationFull); err != nil { t.Fatal(err) }
	if err := id3.WriteTags(destinationFull,id3.TrackTags{Title:"Retagged after move",Artist:"Artist",Album:"Release",AlbumArtist:"Artist",TrackNumber:2},nil); err != nil { t.Fatal(err) }
	secondTracks := readEditorData()
	var relocatedIdentity string
	for _, track := range secondTracks { if track.Path==destinationRel { relocatedIdentity=track.AudioIdentity } }
	if relocatedIdentity!=expectedIdentity { t.Fatalf("relocated track identity mismatch: got=%q want=%q",relocatedIdentity,expectedIdentity) }
}
