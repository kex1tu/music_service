package api

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestSoundCloudQueueDedupThroughRouter(t *testing.T) {
	env := setupContractServer(t)
	post := func(path string, body string) map[string]any {
		t.Helper()
		resp := env.doReq(t, http.MethodPost, path, []byte(body), env.adminCookie)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST %s = %d: %s", path, resp.StatusCode, data)
		}
		var result map[string]any
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := post("/downloads", `{"url":"https://soundcloud.com/artist/song","source":"soundcloud"}`)
	again := post("/downloads", `{"url":"https://www.soundcloud.com/artist/song?in=artist/set","source":"soundcloud"}`)
	if first["id"] == nil || first["id"] != again["id"] {
		t.Fatalf("repeat created a second job: first=%v again=%v", first["id"], again["id"])
	}
	batch := post("/downloads/batch", `{"urls":["https://soundcloud.com/artist/song","https://soundcloud.com/artist/song/","https://soundcloud.com/artist/other"],"source":"soundcloud"}`)
	if batch["total_queued"] != float64(1) {
		t.Fatalf("batch queued %v new jobs, want 1", batch["total_queued"])
	}
	ids, ok := batch["job_ids"].([]any)
	if !ok || len(ids) != 3 || ids[0] != first["id"] || ids[1] != first["id"] || ids[2] == first["id"] {
		t.Fatalf("unexpected batch ids: %v", batch["job_ids"])
	}
	deleteResp := env.doReq(t, http.MethodDelete, "/downloads/"+first["id"].(string), nil, env.adminCookie)
	deleteResp.Body.Close()
	if deleteResp.StatusCode != http.StatusOK {
		t.Fatalf("delete = %d", deleteResp.StatusCode)
	}
	created := post("/downloads", `{"url":"https://soundcloud.com/artist/song","source":"soundcloud"}`)
	if created["id"] == first["id"] {
		t.Fatal("deleted permalink could not be queued again")
	}
}
