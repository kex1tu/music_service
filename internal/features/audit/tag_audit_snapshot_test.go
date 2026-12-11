package audit_test

import (
	"net/http"
	"os"
	"testing"

	"music-manager/internal/features/audit"
	"music-manager/internal/id3"
	"music-manager/internal/services/scanner"
)

func TestAuditTagIssuesLiveSnapshotAfterExternalEdit(t *testing.T) {
	env, _, _ := setupAuditTest(t)
	alpha := "Artist/Album/alpha.mp3"
	beta := "Artist/Album/beta.mp3"
	gamma := "Artist/Album/gamma.mp3"
	delta := "Artist/Album/delta.mp3"
	alphaFull := env.CreateDummyMP3(alpha, "Alpha [Official Video]", "Artist", "Album")
	betaFull := env.CreateDummyMP3(beta, "Beta [Official Video]", "Artist", "Album")
	gammaFull := env.CreateDummyMP3(gamma, "Gamma [Official Video]", "Artist", "Album")
	deltaFull := env.CreateDummyMP3(delta, "Delta", "Artist", "Album")
	scannerSvc := scanner.NewScanner(env.MusicSandbox, env.DB, nil)
	if _, err := scannerSvc.ScanAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	get := func(filter, limit string, total, safe, visible int) audit.TagIssuesResponse {
		t.Helper()
		resp := env.Get("/api/audit/tag-issues?filter=" + filter + "&limit=" + limit)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("tag issues status %d", resp.StatusCode)
		}
		var report audit.TagIssuesResponse
		env.DecodeJSON(resp, &report)
		if report.TotalCount != total || report.SafeCount != safe || len(report.Issues) != visible {
			t.Fatalf("filter=%s limit=%s: got %+v; want total=%d safe=%d visible=%d", filter, limit, report, total, safe, visible)
		}
		for _, item := range report.Issues {
			if item.TagVersion == "" {
				t.Fatalf("visible proposal missing version: %+v", item)
			}
		}
		return report
	}
	get("all", "1", 3, 3, 1)
	// Repeat the report before editing to exercise the metadata cache too.
	get("all", "1", 3, 3, 1)
	edit := func(full, rel, title string) {
		t.Helper()
		before, err := os.Stat(full)
		if err != nil {
			t.Fatal(err)
		}
		tags, err := id3.ReadTags(full, rel)
		if err != nil {
			t.Fatal(err)
		}
		tags.Title = title
		if err := id3.WriteTags(full, *tags, nil); err != nil {
			t.Fatal(err)
		}
		// An external tool may preserve mtime; the cache must still notice a
		// replaced file. Do not rescan or start the watcher.
		if err := os.Chtimes(full, before.ModTime(), before.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	edit(alphaFull, alpha, "Alpha")
	edit(betaFull, beta, "Beta (Clean)")
	edit(deltaFull, delta, "Delta [Official Video]")
	var indexedTitle string
	if err := env.DB.Conn().QueryRow("SELECT title FROM tracks WHERE file_path = ?", alpha).Scan(&indexedTitle); err != nil || indexedTitle == "Alpha" {
		t.Fatalf("fixture must keep stale index, title=%q err=%v", indexedTitle, err)
	}
	get("all", "1", 3, 2, 1)
	get("safe", "1", 2, 2, 1)
	safe := get("safe_autofix", "200", 2, 2, 2)
	seen := map[string]bool{}
	for _, item := range safe.Issues {
		if item.Severity != "safe_autofix" {
			t.Fatalf("wrong safe classification: %+v", item)
		}
		seen[item.FilePath] = true
	}
	if !seen[gamma] || !seen[delta] {
		t.Fatalf("safe results include stale rows: %+v", safe)
	}
	review := get("review_needed", "200", 1, 0, 1)
	if review.Issues[0].FilePath != beta || review.Issues[0].Title != "Beta (Clean)" {
		t.Fatalf("review result does not reflect live metadata: %+v", review)
	}
	if err := os.Remove(gammaFull); err != nil {
		t.Fatal(err)
	}
	get("all", "200", 2, 1, 2)
	var summary audit.AuditSummary
	env.DecodeJSON(env.Get("/api/audit/summary"), &summary)
	if summary.TagIssuesCount != 2 {
		t.Fatalf("summary disagrees with live tag issue list: %+v", summary)
	}
}
