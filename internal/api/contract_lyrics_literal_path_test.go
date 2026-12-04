package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

func TestContract_LyricsLiteralPaths(t *testing.T) {
	env := setupContractServer(t)
	for _, rel := range []string{"Артист %25/01.mp3", "Артист %2f/01.mp3"} {
		t.Run(rel, func(t *testing.T) {
			mp3, err := env.musicSb.Resolve(rel, false, sandbox.LiteralPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := safefs.MkdirAll(filepath.Dir(mp3), 0755); err != nil {
				t.Fatal(err)
			}
			original := []byte("test audio without ID3 lyrics")
			if err := safefs.WriteFile(mp3, original, 0644); err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(map[string]string{"track_path": rel, "content": "[00:01.00]Строка", "kind": "lrc"})
			if err != nil {
				t.Fatal(err)
			}
			resp := env.doReq(t, http.MethodPost, "/lyrics", body, env.adminCookie)
			message, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("save %q: %d %s", rel, resp.StatusCode, message)
			}
			lrc := strings.TrimSuffix(mp3, ".mp3") + ".lrc"
			if data, err := safefs.ReadFile(lrc); err != nil || string(data) != "[00:01.00]Строка" {
				t.Fatalf("sidecar %q: %q, %v", lrc, data, err)
			}
			endpoint := "/lyrics?path=" + url.QueryEscape(rel)
			resp = env.doReq(t, http.MethodGet, endpoint, nil, env.adminCookie)
			var got struct {
				TrackPath string `json:"track_path"`
				Kind      string `json:"kind"`
				Content   string `json:"content"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || got.TrackPath != rel || got.Kind != "lrc" || got.Content != "[00:01.00]Строка" {
				t.Fatalf("read %q: %d %+v", rel, resp.StatusCode, got)
			}
			resp = env.doReq(t, http.MethodDelete, endpoint, nil, env.adminCookie)
			message, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || !bytes.Contains(message, []byte(`"deleted":true`)) {
				t.Fatalf("delete %q: %d %s", rel, resp.StatusCode, message)
			}
			if _, err := safefs.Stat(lrc); !os.IsNotExist(err) {
				t.Fatalf("sidecar remained after delete: %v", err)
			}
			if data, err := safefs.ReadFile(mp3); err != nil || !bytes.Equal(data, original) {
				t.Fatalf("mp3 changed: %q, %v", data, err)
			}
		})
	}
}

func TestContract_LyricsLiteralPathsRejectEscape(t *testing.T) {
	env := setupContractServer(t)
	outside := filepath.Join(t.TempDir(), "outside.mp3")
	if err := os.WriteFile(outside, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	link, err := env.musicSb.Resolve("External.mp3", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../outside.mp3", "bad\x00.mp3", "External.mp3"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			endpoint := "/lyrics?path=" + url.QueryEscape(rel)
			var body []byte
			if method == http.MethodPost {
				body, err = json.Marshal(map[string]string{"track_path": rel, "content": "injected", "kind": "txt"})
				if err != nil {
					t.Fatal(err)
				}
			}
			resp := env.doReq(t, method, endpoint, body, env.adminCookie)
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				t.Fatalf("%s %q unexpectedly succeeded", method, rel)
			}
		}
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "secret" {
		t.Fatalf("external mp3 changed: %q, %v", data, err)
	}
	if _, err := os.Stat(strings.TrimSuffix(outside, ".mp3") + ".txt"); !os.IsNotExist(err) {
		t.Fatalf("external lyrics written: %v", err)
	}

	inside, err := env.musicSb.Resolve("Inside.mp3", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := safefs.WriteFile(inside, []byte("audio"), 0644); err != nil {
		t.Fatal(err)
	}
	sidecar := strings.TrimSuffix(inside, ".mp3") + ".txt"
	if err := os.Symlink(outside, sidecar); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"track_path": "Inside.mp3", "content": "injected", "kind": "lrc"})
	if err != nil {
		t.Fatal(err)
	}
	resp := env.doReq(t, http.MethodPost, "/lyrics", body, env.adminCookie)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("external sidecar symlink unexpectedly allowed")
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "secret" {
		t.Fatalf("external sidecar target changed: %q, %v", data, err)
	}
	if _, err := safefs.Stat(strings.TrimSuffix(inside, ".mp3") + ".lrc"); !os.IsNotExist(err) {
		t.Fatalf("lrc written despite unsafe sidecar: %v", err)
	}
}
