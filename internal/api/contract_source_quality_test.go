package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"music-manager/internal/core/auth"
	"music-manager/internal/features/accounts"
	featureDownloader "music-manager/internal/features/downloader"
	"music-manager/internal/services/resolver"
)

func loadOpenAPIDocForContract(t *testing.T) *openapi3.T {
	t.Helper()
	absSpecDir, err := filepath.Abs(filepath.Join("..", "..", "docs", "api", "openapi"))
	if err != nil {
		t.Fatal(err)
	}
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		return os.ReadFile(uri.Path)
	}
	doc, err := loader.LoadFromFile(filepath.Join(absSpecDir, "openapi.yaml"))
	if err != nil {
		t.Fatalf("load openapi.yaml: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("validate openapi.yaml: %v", err)
	}
	return doc
}

func assertResponseMatchesOpenAPISchema(t *testing.T, doc *openapi3.T, oapiPath string, body []byte) {
	t.Helper()
	pathItem := doc.Paths.Find(oapiPath)
	if pathItem == nil || pathItem.Get == nil {
		t.Fatalf("GET %s missing in OpenAPI spec", oapiPath)
	}
	respRef := pathItem.Get.Responses.Status(http.StatusOK)
	if respRef == nil || respRef.Value == nil {
		t.Fatalf("GET %s 200 response missing in OpenAPI spec", oapiPath)
	}
	media := respRef.Value.Content.Get("application/json")
	if media == nil || media.Schema == nil || media.Schema.Value == nil {
		t.Fatalf("GET %s application/json schema missing in OpenAPI spec", oapiPath)
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode JSON for %s: %v", oapiPath, err)
	}
	if err := media.Schema.Value.VisitJSON(decoded); err != nil {
		t.Fatalf("OpenAPI schema validation failed for GET %s: %v\nbody: %s", oapiPath, err, string(body))
	}
}

func TestContract_SourceAudio_QueueEndpointsAndLegacyJobs(t *testing.T) {
	doc := loadOpenAPIDocForContract(t)
	env := setupContractServer(t)

	// Stage dummy converted file for the READY job so GetJobTracks keeps the ready track.
	stagedRel := "sq-job-1/converted/01. Full.mp3"
	stagedAbs, err := env.tmpSb.Resolve(stagedRel, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(stagedAbs), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stagedAbs, []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), 0644); err != nil {
		t.Fatal(err)
	}

	albumTitle := "Source Quality Album"
	artistName := "Fixture Artist"
	job := &featureDownloader.Job{
		ID:              "sq-job-1",
		Status:          featureDownloader.StatusPartialReady,
		Source:          "soundcloud",
		URL:             "https://soundcloud.com/fixture/album",
		Progress:        100,
		CurrentStep:     "Готово частично",
		TotalTracks:     4,
		CompletedTracks: 1,
		AlbumTitle:      &albumTitle,
		ArtistName:      &artistName,
		AlbumMetadata: resolver.ReleaseMetadata{
			AlbumTitle:  albumTitle,
			AlbumArtist: artistName,
			TotalTracks: 4,
		},
		CreatedAt: "2026-12-01T10:00:00Z",
		Tracks: []resolver.ResolvedTrack{
			{
				TrackID:        "tr-full",
				TrackNumber:    1,
				DiscNumber:     1,
				Title:          "Full Metrics",
				Artist:         artistName,
				Album:          albumTitle,
				AlbumArtist:    artistName,
				Duration:       120,
				AudioSourceURL: "https://soundcloud.com/fixture/full",
				ConvertedPath:  &stagedRel,
				Status:         "ready",
				SourceAudio: &resolver.SourceAudioMetrics{
					SourceCodec:       "mp3",
					SourceBitrate:     160000,
					SpectralRolloffHz: 2024,
				},
			},
			{
				TrackID:        "tr-partial-bitrate",
				TrackNumber:    2,
				DiscNumber:     1,
				Title:          "Codec And Bitrate Only",
				Artist:         artistName,
				Album:          albumTitle,
				AlbumArtist:    artistName,
				Duration:       90,
				AudioSourceURL: "https://soundcloud.com/fixture/partial-br",
				Status:         "ready",
				SourceAudio: &resolver.SourceAudioMetrics{
					SourceCodec:   "pcm_s16le",
					SourceBitrate: 1411200,
				},
			},
			{
				TrackID:        "tr-partial-codec",
				TrackNumber:    3,
				DiscNumber:     1,
				Title:          "Codec Only",
				Artist:         artistName,
				Album:          albumTitle,
				AlbumArtist:    artistName,
				Duration:       95,
				AudioSourceURL: "https://soundcloud.com/fixture/partial-codec",
				Status:         "ready",
				SourceAudio: &resolver.SourceAudioMetrics{
					SourceCodec: "aac",
				},
			},
			{
				TrackID:        "tr-unavailable",
				TrackNumber:    4,
				DiscNumber:     1,
				Title:          "Unavailable Source",
				Artist:         artistName,
				Album:          albumTitle,
				AlbumArtist:    artistName,
				Duration:       80,
				AudioSourceURL: "https://soundcloud.com/fixture/unavailable",
				Status:         "error",
			},
		},
	}

	repo := featureDownloader.NewRepository(env.database.Conn())
	if err := repo.CreateJob(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	env.downloaderSvc.AddJob(job)

	assertTrackMetrics := func(t *testing.T, contextLabel string, tracks []map[string]any) {
		t.Helper()
		if len(tracks) != 4 {
			t.Fatalf("%s: got %d tracks, want 4", contextLabel, len(tracks))
		}
		for i, tr := range tracks {
			if _, hasLegacy := tr["audio_quality"]; hasLegacy {
				t.Fatalf("%s track[%d]: unexpected legacy audio_quality field: %+v", contextLabel, i, tr)
			}
		}

		// 0: full metrics
		sa0, ok := tracks[0]["source_audio"].(map[string]any)
		if !ok {
			t.Fatalf("%s track[0]: expected source_audio object, got %T", contextLabel, tracks[0]["source_audio"])
		}
		if sa0["source_codec"] != "mp3" || sa0["source_bitrate"] != float64(160000) || sa0["spectral_rolloff_hz"] != float64(2024) {
			t.Fatalf("%s track[0] source_audio = %+v", contextLabel, sa0)
		}

		// 1: partial (codec + bitrate, no spectral_rolloff_hz)
		sa1, ok := tracks[1]["source_audio"].(map[string]any)
		if !ok {
			t.Fatalf("%s track[1]: expected source_audio object, got %T", contextLabel, tracks[1]["source_audio"])
		}
		if sa1["source_codec"] != "pcm_s16le" || sa1["source_bitrate"] != float64(1411200) {
			t.Fatalf("%s track[1] source_audio = %+v", contextLabel, sa1)
		}
		if _, hasRolloff := sa1["spectral_rolloff_hz"]; hasRolloff {
			t.Fatalf("%s track[1]: spectral_rolloff_hz must be omitted when 0, got %+v", contextLabel, sa1)
		}

		// 2: partial (codec only)
		sa2, ok := tracks[2]["source_audio"].(map[string]any)
		if !ok {
			t.Fatalf("%s track[2]: expected source_audio object, got %T", contextLabel, tracks[2]["source_audio"])
		}
		if sa2["source_codec"] != "aac" {
			t.Fatalf("%s track[2] source_audio = %+v", contextLabel, sa2)
		}
		if _, hasBitrate := sa2["source_bitrate"]; hasBitrate {
			t.Fatalf("%s track[2]: source_bitrate must be omitted when 0, got %+v", contextLabel, sa2)
		}
		if _, hasRolloff := sa2["spectral_rolloff_hz"]; hasRolloff {
			t.Fatalf("%s track[2]: spectral_rolloff_hz must be omitted when 0, got %+v", contextLabel, sa2)
		}

		// 3: unavailable measurement -> source_audio absent
		if _, hasSA3 := tracks[3]["source_audio"]; hasSA3 {
			t.Fatalf("%s track[3]: expected no source_audio, got %+v", contextLabel, tracks[3]["source_audio"])
		}
	}

	toTrackMaps := func(t *testing.T, raw any) []map[string]any {
		t.Helper()
		arr, ok := raw.([]any)
		if !ok {
			t.Fatalf("expected tracks array, got %T", raw)
		}
		out := make([]map[string]any, 0, len(arr))
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				t.Fatalf("expected track object, got %T", item)
			}
			out = append(out, m)
		}
		return out
	}

	fetchAndValidate := func(method, path, oapiPath string) []byte {
		t.Helper()
		resp := env.doReq(t, method, path, nil, env.adminCookie)
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d: %s", method, path, resp.StatusCode, string(body))
		}
		assertResponseMatchesOpenAPISchema(t, doc, oapiPath, body)
		return body
	}

	// 1. GET /downloads
	listBody := fetchAndValidate(http.MethodGet, "/downloads", "/downloads")
	var listJobs []map[string]any
	if err := json.Unmarshal(listBody, &listJobs); err != nil {
		t.Fatal(err)
	}
	var foundListJob map[string]any
	for _, item := range listJobs {
		if item["id"] == job.ID {
			foundListJob = item
			break
		}
	}
	if foundListJob == nil {
		t.Fatalf("job %s missing from GET /downloads", job.ID)
	}
	assertTrackMetrics(t, "GET /downloads", toTrackMaps(t, foundListJob["tracks"]))

	// 2. GET /downloads/{id}
	jobBody := fetchAndValidate(http.MethodGet, "/downloads/"+job.ID, "/downloads/{id}")
	var singleJob map[string]any
	if err := json.Unmarshal(jobBody, &singleJob); err != nil {
		t.Fatal(err)
	}
	assertTrackMetrics(t, "GET /downloads/{id}", toTrackMaps(t, singleJob["tracks"]))

	// 3. GET /downloads/{id}/tracks
	tracksBody := fetchAndValidate(http.MethodGet, "/downloads/"+job.ID+"/tracks", "/downloads/{id}/tracks")
	var tracksPayload map[string]any
	if err := json.Unmarshal(tracksBody, &tracksPayload); err != nil {
		t.Fatal(err)
	}
	assertTrackMetrics(t, "GET /downloads/{id}/tracks", toTrackMaps(t, tracksPayload["tracks"]))

	// 4. Legacy job stored in SQLite with audio_quality (no migration needed)
	legacySelection := `{
		"tracks": [{
			"track_id": "legacy-tr-1",
			"track_number": 1,
			"disc_number": 1,
			"title": "Legacy Song",
			"artist": "Legacy Artist",
			"album": "Legacy Album",
			"album_artist": "Legacy Artist",
			"duration": 210,
			"audio_source_url": "https://soundcloud.com/legacy/song",
			"status": "ready",
			"audio_quality": {
				"source_codec": "aac",
				"source_bitrate": 128000,
				"cutoff_hz": 15500,
				"quality_tier": "upscaled_128k",
				"description": "YouTube AAC 128k"
			}
		}],
		"metadata": {
			"album_title": "Legacy Album",
			"album_artist": "Legacy Artist",
			"total_tracks": 1
		}
	}`
	const legacyJobID = "legacy-aq-job"
	if _, err := env.database.Conn().Exec(`
		INSERT INTO download_jobs (
			id, status, source, url, progress, current_step, total_tracks, completed_tracks,
			album_title, artist_name, selection_json
		) VALUES (?, 'READY', 'deezer', 'https://www.deezer.com/album/777', 100, 'Готово', 1, 1, 'Legacy Album', 'Legacy Artist', ?)
	`, legacyJobID, legacySelection); err != nil {
		t.Fatalf("insert legacy job: %v", err)
	}

	// Open legacy job through a fresh service + real Chi router (simulating app restart without migration).
	restartedSvc := featureDownloader.NewService(featureDownloader.ServiceConfig{
		Repo:          featureDownloader.NewRepository(env.database.Conn()),
		TmpSandbox:    env.tmpSb,
		MusicSandbox:  env.musicSb,
		MaxConcurrent: 1,
	})
	restartedSvc.PauseQueue()
	if err := restartedSvc.Start(context.Background()); err != nil {
		t.Fatalf("start restarted service with legacy job: %v", err)
	}
	t.Cleanup(func() { _ = restartedSvc.Close() })

	restartedRouter := NewRouter(RouterParams{
		Config:           env.cfg,
		AuthHandler:      accounts.NewAuthHandler(env.cfg, env.accounts),
		Users:            env.accounts,
		DownloaderModule: featureDownloader.NewModule(restartedSvc, env.deezerClient),
	})
	restartedSrv := httptest.NewServer(restartedRouter)
	t.Cleanup(restartedSrv.Close)

	// Re-use valid session cookie signed with the same env.cfg.SecretKey.
	_ = auth.Middleware(env.cfg.SecretKey)

	doRestartedReq := func(path, oapiPath string) []byte {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, restartedSrv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(env.adminCookie)
		resp, err := restartedSrv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s on restarted router = %d: %s", path, resp.StatusCode, string(body))
		}
		assertResponseMatchesOpenAPISchema(t, doc, oapiPath, body)
		return body
	}

	// Before re-measurement: legacy job opens cleanly, audio_quality & source_audio both absent.
	for _, tc := range []struct {
		path, oapiPath string
	}{
		{"/downloads/" + legacyJobID, "/downloads/{id}"},
		{"/downloads/" + legacyJobID + "/tracks", "/downloads/{id}/tracks"},
	} {
		b := doRestartedReq(tc.path, tc.oapiPath)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		trList := toTrackMaps(t, m["tracks"])
		if len(trList) != 1 {
			t.Fatalf("%s expected 1 track, got %d", tc.path, len(trList))
		}
		if _, hasLegacy := trList[0]["audio_quality"]; hasLegacy {
			t.Fatalf("%s leaked audio_quality: %+v", tc.path, trList[0])
		}
		if _, hasSA := trList[0]["source_audio"]; hasSA {
			t.Fatalf("%s unexpectedly had source_audio before re-measurement: %+v", tc.path, trList[0])
		}
	}

	// Check GET /downloads list includes legacy job without audio_quality.
	listLegacyBody := doRestartedReq("/downloads", "/downloads")
	var listLegacy []map[string]any
	if err := json.Unmarshal(listLegacyBody, &listLegacy); err != nil {
		t.Fatal(err)
	}
	foundLegacy := false
	for _, item := range listLegacy {
		if item["id"] == legacyJobID {
			foundLegacy = true
			trList := toTrackMaps(t, item["tracks"])
			if _, hasLegacy := trList[0]["audio_quality"]; hasLegacy {
				t.Fatalf("GET /downloads leaked audio_quality on legacy job: %+v", trList[0])
			}
		}
	}
	if !foundLegacy {
		t.Fatalf("legacy job %s missing from GET /downloads", legacyJobID)
	}

	// After a new measurement is recorded on the legacy job, source_audio appears across endpoints.
	legacyJob, ok := restartedSvc.GetJob(legacyJobID)
	if !ok {
		t.Fatalf("GetJob(%s) returned false", legacyJobID)
	}
	legacyJob.UpdateTrack(0, func(tr *resolver.ResolvedTrack) {
		tr.SourceAudio = &resolver.SourceAudioMetrics{
			SourceCodec:       "opus",
			SourceBitrate:     128000,
			SpectralRolloffHz: 19200,
		}
	})
	if err := featureDownloader.NewRepository(env.database.Conn()).SaveJob(context.Background(), legacyJob); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path, oapiPath string
	}{
		{"/downloads/" + legacyJobID, "/downloads/{id}"},
		{"/downloads/" + legacyJobID + "/tracks", "/downloads/{id}/tracks"},
	} {
		b := doRestartedReq(tc.path, tc.oapiPath)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		trList := toTrackMaps(t, m["tracks"])
		sa, ok := trList[0]["source_audio"].(map[string]any)
		if !ok {
			t.Fatalf("%s expected source_audio after re-measurement, got %T", tc.path, trList[0]["source_audio"])
		}
		if sa["source_codec"] != "opus" || sa["source_bitrate"] != float64(128000) || sa["spectral_rolloff_hz"] != float64(19200) {
			t.Fatalf("%s unexpected source_audio: %+v", tc.path, sa)
		}
	}
}
