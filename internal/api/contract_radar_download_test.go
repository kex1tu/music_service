package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"music-manager/internal/db"
)

func TestContractRadarDownloadReceipt(t *testing.T) {
	env := setupContractServer(t)
	const url = "https://www.deezer.com/album/42"
	release := &db.RadarReleaseEntity{
		ArtistName: "Artist", Title: "Album", ReleaseType: "album",
		SourceURL: url, Status: "new", IsRadar: true,
	}
	if err := env.database.UpsertRadarRelease(t.Context(), release); err != nil {
		t.Fatal(err)
	}
	body := []byte(fmt.Sprintf(`{"url":%q,"source":"auto","radar_release_id":%d}`, url, release.ID))
	post := func(want int) string {
		t.Helper()
		resp := env.doReq(t, http.MethodPost, "/downloads", body, env.adminCookie)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("download: %d %s %v", resp.StatusCode, data, err)
		}
		if want != http.StatusOK {
			return ""
		}
		var job struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &job); err != nil || job.ID == "" {
			t.Fatalf("invalid job: %s %v", data, err)
		}
		return job.ID
	}
	if resp := env.doReq(t, http.MethodPost, "/downloads", body, nil); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("unauthorized download = %d", resp.StatusCode)
	} else {
		resp.Body.Close()
	}
	first := post(http.StatusOK)
	if second := post(http.StatusOK); first != second {
		t.Fatalf("duplicate job: %s != %s", first, second)
	}
	if err := env.downloaderSvc.DeleteJob(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	if err := env.database.SetRadarReleaseStatus(t.Context(), release.ID, "new"); err != nil {
		t.Fatal(err)
	}
	post(http.StatusConflict)
	got, err := env.database.GetRadarReleaseByID(t.Context(), release.ID)
	if err != nil || got.Status != "new" {
		t.Fatalf("conflict hid release: %+v %v", got, err)
	}
}
