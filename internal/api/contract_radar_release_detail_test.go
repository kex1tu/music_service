package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"music-manager/internal/db"
)

func TestContract_RadarReleaseDetail(t *testing.T) {
	env := setupContractServer(t)
	release := &db.RadarReleaseEntity{
		ArtistName: "Catalog Artist", Title: "Real Album", ReleaseType: "album",
		TrackCount: 9, SourceURL: "https://example.test/release", Status: "new", IsRadar: true,
		Tracklist: []db.CatalogTrack{{
			BackfillSelection: db.BackfillSelection{TrackPosition: db.ReleasePosition(1, 1)},
			Title:             "Stored song", Artist: "Catalog Artist", Duration: 180,
		}},
	}
	if err := env.database.UpsertRadarRelease(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/radar/releases/%d", release.ID)
	resp := env.doReq(t, http.MethodGet, path, nil, nil)
	unauthBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") || len(unauthBody) == 0 {
		t.Fatalf("unauthorized detail: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/radar/releases/0", http.StatusBadRequest},
		{"/api/radar/releases/invalid", http.StatusBadRequest},
		{"/api/radar/releases/99999999", http.StatusNotFound},
	} {
		resp := env.doReq(t, http.MethodGet, tc.path, nil, env.adminCookie)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.want || !strings.Contains(resp.Header.Get("Content-Type"), "application/json") || !strings.Contains(string(body), "error") {
			t.Fatalf("%s: status=%d body=%s", tc.path, resp.StatusCode, body)
		}
	}
	read := func() struct {
		ID              int64             `json:"id"`
		TrackCount      int               `json:"track_count"`
		Tracks          []db.CatalogTrack `json:"tracks"`
		TracklistStatus string            `json:"tracklist_status"`
	} {
		t.Helper()
		resp := env.doReq(t, http.MethodGet, path, nil, env.adminCookie)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("detail status=%d body=%s", resp.StatusCode, body)
		}
		var result struct {
			ID              int64             `json:"id"`
			TrackCount      int               `json:"track_count"`
			Tracks          []db.CatalogTrack `json:"tracks"`
			TracklistStatus string            `json:"tracklist_status"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	got := read()
	if got.ID != release.ID || got.TrackCount != 9 || got.TracklistStatus != "available" || len(got.Tracks) != 1 || got.Tracks[0].Title != "Stored song" {
		t.Fatalf("valid detail: %+v", got)
	}
	if _, err := env.database.Conn().ExecContext(context.Background(), "UPDATE radar_releases SET tracklist = ? WHERE id = ?", "not json", release.ID); err != nil {
		t.Fatal(err)
	}
	got = read()
	if got.TracklistStatus != "unavailable" || got.Tracks == nil || len(got.Tracks) != 0 || got.TrackCount != 9 {
		t.Fatalf("damaged detail: %+v", got)
	}
	for _, endpoint := range []string{"/api/radar/feed", "/api/radar/artists/Catalog%20Artist/discography"} {
		resp := env.doReq(t, http.MethodGet, endpoint, nil, env.adminCookie)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || strings.Contains(string(body), "tracklist_status") || strings.Contains(string(body), "Stored song") {
			t.Fatalf("existing response changed: %s %d %s", endpoint, resp.StatusCode, body)
		}
	}
}
