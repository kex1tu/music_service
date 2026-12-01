package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"music-manager/internal/features/downloader"
	"music-manager/internal/features/filemanager"
	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
	"music-manager/internal/testkit"
)

func integrationJSON(t *testing.T, it *integrationContext, cookie *http.Cookie, method, path string, payload, result any, status int) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, it.server.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != status {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, status, data)
	}
	if result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			t.Fatalf("%s %s: decode: %v: %s", method, path, err, data)
		}
	}
}

func TestIntegration_PreflightSelectionUsesProductionQueue(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)
	album := resolver.DeezerAlbum{ID: 302127, Title: "Discovery", NbTracks: 2,
		Artist: resolver.DeezerArtist{ID: 27, Name: "Daft Punk"},
		Tracks: &resolver.DeezerTrackList{Data: []resolver.DeezerTrack{
			{ID: 101, Title: "One More Time", TrackPosition: 1, DiskNumber: 1, Artist: resolver.DeezerArtist{Name: "Daft Punk"}},
			{ID: 102, Title: "Aerodynamic", TrackPosition: 2, DiskNumber: 1, Artist: resolver.DeezerArtist{Name: "Daft Punk"}},
		}},
	}
	catalog := httptestCatalog(t, album)
	it.deezerClient.SetBaseURL(catalog.URL)
	const sourceURL = "https://www.deezer.com/album/302127"
	type selectionRequest struct {
		URL            string `json:"url"`
		Source         string `json:"source"`
		PreflightID    string `json:"preflight_id"`
		SelectedTracks []int  `json:"selected_track_indices"`
	}
	for _, prefix := range []string{"/downloads", "/api/downloads"} {
		t.Run(prefix, func(t *testing.T) {
			var preview struct {
				PreflightID string `json:"preflight_id"`
				Tracks      []struct {
					Title string `json:"title"`
				} `json:"tracks"`
			}
			integrationJSON(t, it, cookie, "POST", prefix+"/preflight", map[string]string{
				"url": sourceURL, "source": "deezer",
			}, &preview, http.StatusOK)
			if preview.PreflightID == "" || len(preview.Tracks) != 2 || preview.Tracks[1].Title != "Aerodynamic" {
				t.Fatalf("unexpected preview: %+v", preview)
			}
			// Invalid selections must not leave a persisted or in-memory job.
			selection := selectionRequest{URL: sourceURL, Source: "deezer", PreflightID: preview.PreflightID}
			for _, indices := range [][]int{{2}, {1, 1}} {
				selection.SelectedTracks = indices
				integrationJSON(t, it, cookie, "POST", "/downloads", selection, nil, http.StatusBadRequest)
			}
			if stored, err := it.downloader.Repo().GetAllJobs(t.Context()); err != nil || len(stored) != 0 {
				t.Fatalf("invalid requests left persisted jobs: %+v, %v", stored, err)
			}
			var job downloader.Job
			selection.SelectedTracks = []int{1}
			integrationJSON(t, it, cookie, "POST", "/downloads", selection, &job, http.StatusOK)
			var polled downloader.Job
			integrationJSON(t, it, cookie, "GET", "/downloads/"+job.ID, nil, &polled, 200)
			stored, err := it.downloader.Repo().GetJob(t.Context(), job.ID)
			if err != nil || stored == nil {
				t.Fatalf("persisted queue job: %+v, %v", stored, err)
			}
			for _, got := range []*downloader.Job{&job, &polled, stored} {
				if got.Status != downloader.StatusQueued || len(got.Tracks) != 1 || got.Tracks[0].Title != "Aerodynamic" ||
					len(got.SelectedTrackIndices) != 1 || got.SelectedTrackIndices[0] != 1 {
					t.Fatalf("selection was not frozen: %+v", got)
				}
			}
			var listed []*downloader.Job
			integrationJSON(t, it, cookie, "GET", "/downloads/", nil, &listed, 200)
			if len(listed) != 1 {
				t.Fatalf("invalid requests left extra jobs: %+v", listed)
			}
			integrationJSON(t, it, cookie, "DELETE", "/downloads/"+job.ID, nil, nil, 200)
		})
	}
}

func httptestCatalog(t *testing.T, album resolver.DeezerAlbum) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/album/302127" {
			_ = json.NewEncoder(w).Encode(album)
		} else {
			_, _ = io.WriteString(w, `{"data":[]}`)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// Only the external download is replaced. The worker, FFmpeg, ID3, organizer,
// scanner and SQLite all run normally; the fake ELF cannot access the network.
func setupIntegrationMedia(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is required")
		}
	}
	dir := t.TempDir()
	fixture := filepath.Join(dir, "source.mp3")
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=1000:duration=2", "-b:a", "160k", fixture)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("audio fixture: %v: %s", err, out)
	}
	const fake = `package main
import ("os"; "strings")
func main() {
 for i, arg := range os.Args {
  if arg == "-o" && i+1 < len(os.Args) {
   data, err := os.ReadFile(os.Getenv("MUSIC_MANAGER_API_TEST_AUDIO")); if err != nil { panic(err) }
   if err := os.WriteFile(strings.ReplaceAll(os.Args[i+1], "%(ext)s", "mp3"), data, 0600); err != nil { panic(err) }
   return
  }
 }
 panic("unexpected yt-dlp invocation")
}`
	src := filepath.Join(dir, "download.go")
	if err := os.WriteFile(src, []byte(fake), 0600); err != nil {
		t.Fatal(err)
	}
	cmd = exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, "yt-dlp"), src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build yt-dlp fixture: %v: %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "deno"), []byte("#!/bin/sh\nprintf 'deno 2.9.8\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSIC_MANAGER_API_TEST_AUDIO", fixture)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestIntegration_RedownloadConfirmationUsesProductionModules(t *testing.T) {
	setupIntegrationMedia(t)
	for _, prefix := range []string{"/files", "/api/files"} {
		t.Run(prefix, func(t *testing.T) {
			it := setupIntegrationServer(t)
			cookie := loginForCookie(t, it.server.URL)
			const path = "Band/Album/01. Original.mp3"
			const originalGenre = "Original custom genre"
			original, err := testkit.CreateDummyMP3WithTags(it.musicSb, path, id3.TrackTags{
				Title: "Original", Artist: "Band", Album: "Album", AlbumArtist: "Band",
				TrackNumber: 1, TrackTotal: 1, DiscNumber: 1, DiscTotal: 1, Year: 2026,
				Genre: originalGenre,
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			originalBytes, err := os.ReadFile(original)
			if err != nil {
				t.Fatal(err)
			}
			lrc, err := it.musicSb.Resolve("Band/Album/01. Original.lrc", false)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(lrc, []byte("[00:00.00] Original lyrics"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := it.scanner.ScanAll(t.Context()); err != nil {
				t.Fatal(err)
			}
			var redownload filemanager.RedownloadResponse
			integrationJSON(t, it, cookie, "POST", prefix+"/redownload", filemanager.RedownloadRequest{Path: path, DeleteExisting: true, ChooseSource: true}, &redownload, 200)
			var job downloader.Job
			integrationJSON(t, it, cookie, "GET", "/downloads/"+redownload.JobID, nil, &job, 200)
			if redownload.Deleted || !job.IsRedownload || job.Status != downloader.StatusWaitingSource || len(job.Tracks) != 1 {
				t.Fatalf("expected staged replacement: %+v, %+v", redownload, &job)
			}
			trackID := job.Tracks[0].TrackID
			confirmPath := prefix + "/redownload/" + job.ID + "/confirm"
			confirm := map[string]any{"track_ids": []string{trackID}}
			integrationJSON(t, it, cookie, "POST", confirmPath, confirm, nil, 409)
			integrationJSON(t, it, cookie, "POST", "/api/downloads/tracks/"+trackID+"/bind-source", map[string]string{
				"job_id": job.ID, "target_url": "https://soundcloud.com/fixture/replacement",
			}, nil, 200)
			integrationJSON(t, it, cookie, "POST", "/downloads/resume", nil, nil, 200)
			deadline := time.Now().Add(10 * time.Second)
			for {
				job = downloader.Job{}
				integrationJSON(t, it, cookie, "GET", "/downloads/"+redownload.JobID, nil, &job, 200)
				if job.Status == downloader.StatusReady {
					break
				}
				if job.Status == downloader.StatusError || time.Now().After(deadline) {
					t.Fatalf("replacement did not become ready: %+v", &job)
				}
				time.Sleep(20 * time.Millisecond)
			}
			if got, err := os.ReadFile(original); err != nil || !bytes.Equal(got, originalBytes) {
				t.Fatalf("original changed before confirmation: %v", err)
			}
			type confirmationResponse struct {
				Results []struct {
					TrackID string `json:"track_id"`
					Path    string `json:"path"`
					Error   string `json:"error"`
				}
			}
			var reply confirmationResponse
			integrationJSON(t, it, cookie, "POST", confirmPath, confirm, &reply, http.StatusOK)
			if len(reply.Results) != 1 || reply.Results[0].TrackID != trackID || reply.Results[0].Error != "" || reply.Results[0].Path != path {
				t.Fatalf("confirmation failed: %+v", reply)
			}
			stored, err := it.downloader.Repo().GetJob(t.Context(), job.ID)
			if err != nil || stored == nil || len(stored.RedownloadTargets) != 1 || !stored.RedownloadTargets[0].Confirmed {
				t.Fatalf("confirmation receipt missing: %+v, %v", stored, err)
			}

			// A repeated confirmation must return the receipt without writing it again.
			if _, err := it.database.Conn().ExecContext(t.Context(), `
				CREATE TRIGGER reject_confirmed_receipt_update
				BEFORE UPDATE OF selection_json ON download_jobs
				WHEN json_extract(OLD.selection_json, '$.redownload_targets[0].confirmed') = 1
				BEGIN SELECT RAISE(ABORT, 'unexpected confirmation receipt rewrite'); END
			`); err != nil {
				t.Fatal(err)
			}
			var replay confirmationResponse
			integrationJSON(t, it, cookie, "POST", confirmPath, confirm, &replay, http.StatusOK)
			if len(replay.Results) != 1 || replay.Results[0] != reply.Results[0] {
				t.Fatalf("repeated confirmation returned %+v, want %+v", replay.Results, reply.Results)
			}

			tags, err := id3.ReadTags(original, path)
			if err != nil || tags.SourceURL != "https://soundcloud.com/fixture/replacement" || tags.Bitrate != 320 {
				t.Fatalf("imported metadata: %+v, %v", tags, err)
			}
			if tags.Genre != originalGenre {
				t.Fatalf("imported genre = %q, want %q", tags.Genre, originalGenre)
			}
			if got, err := os.ReadFile(lrc); err != nil || string(got) != "[00:00.00] Original lyrics" {
				t.Fatalf("original lyrics lost: %q, %v", got, err)
			}
			var source string
			if err := it.database.Conn().QueryRow("SELECT source_url FROM tracks WHERE file_path = ?", reply.Results[0].Path).Scan(&source); err != nil || source != tags.SourceURL {
				t.Fatalf("import not indexed: %q, %v", source, err)
			}
			integrationJSON(t, it, cookie, "DELETE", "/downloads/"+job.ID+"?imported=true", nil, nil, 200)
			integrationJSON(t, it, cookie, "GET", "/downloads/"+job.ID, nil, nil, 404)
		})
	}
}

// These URLs are the public contract formerly registered by DownloadHandler.
// Every route must continue to exist behind auth after removing that branch.
func TestIntegration_DownloaderPublicRoutesRemainProtected(t *testing.T) {
	it := setupIntegrationServer(t)
	for method, paths := range map[string][]string{
		"GET": {"/downloads/", "/downloads/discography", "/downloads/queue/summary", "/downloads/job", "/downloads/job/tracks",
			"/downloads/candidates", "/downloads/preview", "/api/downloads/candidates", "/api/downloads/preview"},
		"POST": {"/downloads/", "/downloads/batch", "/downloads/torrent", "/downloads/queue/clear", "/downloads/clear-completed",
			"/downloads/retry-failed", "/downloads/pause", "/downloads/resume", "/downloads/job/retry",
			"/downloads/tracks/track/switch-version", "/downloads/tracks/track/bind-source", "/downloads/backfill/bind-source",
			"/api/downloads/tracks/track/switch-version", "/api/downloads/tracks/track/bind-source", "/api/downloads/backfill/bind-source"},
		"DELETE": {"/downloads/completed", "/downloads/job"},
	} {
		for _, path := range paths {
			t.Run(method+" "+path, func(t *testing.T) {
				integrationJSON(t, it, nil, method, path, nil, nil, http.StatusUnauthorized)
			})
		}
	}
}

func TestIntegration_AudioPreviewAliases(t *testing.T) {
	it := setupIntegrationServer(t)
	cookie := loginForCookie(t, it.server.URL)
	it.downloaderModule.SetPreviewStreamer(func(ctx context.Context, target string, w http.ResponseWriter) error {
		if target != "https://soundcloud.com/fixture/preview" {
			return fmt.Errorf("unexpected target: %s", target)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, err := io.WriteString(w, "preview-fixture")
		return err
	})
	for _, prefix := range []string{"/downloads", "/api/downloads"} {
		integrationJSON(t, it, nil, "GET", prefix+"/preview?url=https://soundcloud.com/fixture/preview", nil, nil, 401)
		integrationJSON(t, it, cookie, "GET", prefix+"/preview?url=https://example.com/blocked", nil, nil, 400)
		req, _ := http.NewRequestWithContext(t.Context(), "GET", it.server.URL+prefix+"/preview?url="+url.QueryEscape("https://soundcloud.com/fixture/preview"), nil)
		req.AddCookie(cookie)
		resp, err := it.server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "audio/mpeg" || string(data) != "preview-fixture" {
			t.Fatalf("preview alias %s: status=%d body=%q err=%v", prefix, resp.StatusCode, data, err)
		}
	}
}
