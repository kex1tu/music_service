package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestContract_AuditVersionedWritesAndPartialAliases(t *testing.T) {
	env := setupContractServer(t)
	const folder = "ContractArtist/ContractAlbum"
	const a = folder + "/01. First.mp3"
	const b = folder + "/02. Second.mp3"
	absA := createTestMP3File(t, env.musicSb, a, "ContractArtist", "ContractAlbum", "First", 1)
	absB := createTestMP3File(t, env.musicSb, b, "ContractArtist", "ContractAlbum", "Second", 2)
	if err := env.scanner.IndexFile(absA, a); err != nil {
		t.Fatal(err)
	}
	if err := env.scanner.IndexFile(absB, b); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	version := func(path string) string {
		t.Helper()
		resp := env.doReq(t, "GET", "/api/audit/tag-issues/catalog-match?path="+url.QueryEscape(path), nil, env.adminCookie)
		defer resp.Body.Close()
		var result struct {
			TagVersion string `json:"tag_version"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || resp.StatusCode != http.StatusOK || result.TagVersion == "" {
			t.Fatalf("catalog version: status=%d result=%+v err=%v", resp.StatusCode, result, err)
		}
		return result.TagVersion
	}
	post := func(path string, payload any, status int) map[string]json.RawMessage {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		resp := env.doReq(t, "POST", path, body, env.adminCookie)
		defer resp.Body.Close()
		var result map[string]json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || resp.StatusCode != status {
			t.Fatalf("%s: status=%d want=%d result=%v err=%v", path, resp.StatusCode, status, result, err)
		}
		return result
	}
	batch := func(result map[string]json.RawMessage, fixed, total int) {
		t.Helper()
		for _, field := range []string{"success", "fixed_count", "total_found", "errors"} {
			if _, ok := result[field]; !ok {
				t.Fatalf("required response field %s absent", field)
			}
		}
		var success bool
		var fixedCount, totalFound int
		var errs []string
		if json.Unmarshal(result["success"], &success) != nil ||
			json.Unmarshal(result["fixed_count"], &fixedCount) != nil ||
			json.Unmarshal(result["total_found"], &totalFound) != nil ||
			json.Unmarshal(result["errors"], &errs) != nil ||
			success || fixedCount != fixed || totalFound != total || len(errs) == 0 ||
			!strings.Contains(strings.Join(errs, " "), b) {
			t.Fatalf("invalid partial batch result: %v", result)
		}
	}
	for i, prefix := range []string{"/api/audit/tag-issues", "/files/audit/tag-issues", "/tags/audit"} {
		beforeA, beforeB := read(absA), read(absB)
		for _, endpoint := range []string{"/fix", "/apply-catalog"} {
			for _, v := range []string{"", "stale-version"} {
				payload := map[string]any{"path": a, "title": "Must not write"}
				if v != "" {
					payload["expected_version"] = v
				}
				post(prefix+endpoint, payload, http.StatusConflict)
			}
		}
		if !bytes.Equal(beforeA, read(absA)) || !bytes.Equal(beforeB, read(absB)) {
			t.Fatal("unversioned or stale single request mutated media")
		}
		batch(post(prefix+"/fix-selected", map[string]any{"items": []map[string]any{
			{"path": a, "title": fmt.Sprintf("Edited %d", i), "expected_version": version(a)},
			{"path": b, "title": "Must not write"},
		}}, http.StatusOK), 1, 2)
		if bytes.Equal(beforeA, read(absA)) || !bytes.Equal(beforeB, read(absB)) {
			t.Fatal("partial selected write affected the wrong media")
		}
		beforeA = read(absA)
		batch(post(prefix+"/apply-catalog-album", map[string]any{
			"folder_path": folder,
			"tracks": []map[string]any{
				{"path": a, "title": "Must not write", "expected_version": version(a)},
				{"path": b, "title": "Must not write", "expected_version": "stale-version"},
			},
		}, http.StatusOK), 0, 2)
		if !bytes.Equal(beforeA, read(absA)) || !bytes.Equal(beforeB, read(absB)) {
			t.Fatal("stale album proposal mutated media")
		}
	}
	post("/api/audit/incomplete-albums/download-missing", map[string]any{"path": folder}, http.StatusBadRequest)
	post("/api/audit/incomplete-albums/download-missing", map[string]any{
		"path": folder, "positions": []map[string]any{{"disc_number": 1, "track_number": 3}},
	}, http.StatusConflict)
}
