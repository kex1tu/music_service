package downloader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"music-manager/internal/services/resolver"
	"music-manager/internal/testkit"
)

func TestQueueReportsMeasuredSourceAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is required")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is required")
	}
	fixture := filepath.Join(t.TempDir(), "tone.mp3")
	cmd := exec.CommandContext(t.Context(), ffmpeg, "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=2000:sample_rate=44100:duration=2", "-c:a", "libmp3lame", "-b:a", "160k", fixture)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate 160 kbps MP3: %v: %s", err, out)
	}
	t.Setenv("MUSIC_MANAGER_TEST_RAW_FIXTURE", fixture)
	t.Setenv("MUSIC_MANAGER_TEST_FFPROBE", ffprobe)
	mockDir := setupFeatureMockMediaBinaries(t)
	if err := os.Remove(filepath.Join(mockDir, "ffmpeg")); err != nil {
		t.Fatal(err)
	}
	// Remove the staged file after duration validation, so the quality probe
	// encounters a genuinely absent file after a successful download.
	probe := `#!/bin/sh
if [ "$3" = '-print_format' ] && [ -n "$MUSIC_MANAGER_TEST_REMOVE_AFTER_VALIDATION" ]; then
    "$MUSIC_MANAGER_TEST_FFPROBE" "$@" && rm -- "$MUSIC_MANAGER_TEST_REMOVE_AFTER_VALIDATION"
    exit $?
fi
exec "$MUSIC_MANAGER_TEST_FFPROBE" "$@"
`
	if err := os.WriteFile(filepath.Join(mockDir, "ffprobe"), []byte(probe), 0755); err != nil {
		t.Fatal(err)
	}
	env := testkit.NewEnv(t)
	repo := NewRepository(env.DB.Conn())
	service := NewService(ServiceConfig{Repo: repo, TmpSandbox: env.TmpSandbox, MusicSandbox: env.MusicSandbox})
	for _, tc := range []struct {
		id     string
		status JobStatus
	}{
		{id: "measured", status: StatusReady},
		{id: "missing", status: StatusError},
	} {
		t.Run(tc.id, func(t *testing.T) {
			if tc.id == "missing" {
				path, err := env.TmpSandbox.Resolve(filepath.Join(tc.id, "raw", "01_track.mp3"), true)
				if err != nil {
					t.Fatal(err)
				}
				t.Setenv("MUSIC_MANAGER_TEST_REMOVE_AFTER_VALIDATION", path)
			}
			track := resolver.ResolvedTrack{TrackID: tc.id, TrackNumber: 1, Title: "Tone", Duration: 2}
			selectManualSource(&track, "https://soundcloud.com/fixture/tone", resolver.PolicyRelease)
			job := &Job{ID: tc.id, Tracks: []resolver.ResolvedTrack{track}}
			service.executeJob(t.Context(), job)
			if job.Status != tc.status {
				t.Fatalf("status = %s, want %s, tracks = %+v", job.Status, tc.status, job.Tracks)
			}
			if err := repo.SaveJob(t.Context(), job); err != nil {
				t.Fatal(err)
			}
			loaded, err := repo.GetJob(t.Context(), job.ID)
			if err != nil {
				t.Fatal(err)
			}
			queue := NewService(ServiceConfig{})
			queue.AddJob(loaded)
			response := httptest.NewRecorder()
			NewModule(queue).ListJobs(response, httptest.NewRequest(http.MethodGet, "/downloads", nil))
			var jobs []struct {
				Tracks []struct {
					Legacy json.RawMessage `json:"audio_quality"`
					Source *struct {
						Codec   string `json:"source_codec"`
						Bitrate int    `json:"source_bitrate"`
						Rolloff int    `json:"spectral_rolloff_hz"`
					} `json:"source_audio"`
				} `json:"tracks"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &jobs); err != nil || len(jobs) != 1 || len(jobs[0].Tracks) != 1 {
				t.Fatalf("queue response: %s, decode error: %v", response.Body, err)
			}
			got := jobs[0].Tracks[0]
			if got.Legacy != nil {
				t.Errorf("legacy quality data in queue: %s", got.Legacy)
			}
			if tc.id == "missing" {
				if got.Source != nil {
					t.Errorf("missing file returned source audio: %+v", got.Source)
				}
				return
			}
			if got.Source == nil || got.Source.Codec != "mp3" || got.Source.Bitrate != 160000 ||
				got.Source.Rolloff < 1900 || got.Source.Rolloff > 2200 {
				t.Fatalf("source audio = %+v, want MP3 160 kbps with rolloff near 2 kHz", got.Source)
			}
			t.Logf("queue reported MP3 %d kbps, rolloff %d Hz", got.Source.Bitrate/1000, got.Source.Rolloff)
		})
	}
}
