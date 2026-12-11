package downloader

import (
	"music-manager/internal/core/auth"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"music-manager/internal/services/resolver"
	"music-manager/internal/testkit"
)

func assertConvertedMP3_320CBR44100(t *testing.T, ffprobeBin, mp3Path string) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), ffprobeBin,
		"-v", "error",
		"-select_streams", "a:0",
		"-show_entries", "stream=codec_name,bit_rate,sample_rate",
		"-of", "json",
		mp3Path,
	).Output()
	if err != nil {
		t.Fatalf("ffprobe converted MP3 %s: %v", mp3Path, err)
	}
	var parsed struct {
		Streams []struct {
			CodecName  string `json:"codec_name"`
			BitRate    string `json:"bit_rate"`
			SampleRate string `json:"sample_rate"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.Streams) == 0 {
		t.Fatalf("decode ffprobe output for %s: %v (%s)", mp3Path, err, string(out))
	}
	st := parsed.Streams[0]
	if st.CodecName != "mp3" || st.BitRate != "320000" || st.SampleRate != "44100" {
		t.Fatalf("converted MP3 %s stream = %+v, want mp3 320000 bps 44100 Hz", mp3Path, st)
	}
}

func TestQueueReportsMeasuredSourceAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is required")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is required")
	}
	tmpFixtures := t.TempDir()
	toneFixture := filepath.Join(tmpFixtures, "tone.mp3")
	cmd := exec.CommandContext(t.Context(), ffmpeg, "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=2000:sample_rate=44100:duration=2", "-c:a", "libmp3lame", "-b:a", "160k", toneFixture)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate 160 kbps MP3: %v: %s", err, out)
	}
	silentFixture := filepath.Join(tmpFixtures, "silent.mp3")
	cmdSilent := exec.CommandContext(t.Context(), ffmpeg, "-v", "error", "-f", "lavfi", "-i",
		"anullsrc=r=44100:cl=stereo:d=1", "-c:a", "libmp3lame", "-b:a", "128k", silentFixture)
	if out, err := cmdSilent.CombinedOutput(); err != nil {
		t.Fatalf("generate silent 128 kbps MP3: %v: %s", err, out)
	}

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
		id      string
		fixture string
		status  JobStatus
	}{
		{id: "measured", fixture: toneFixture, status: StatusReady},
		{id: "partial", fixture: silentFixture, status: StatusReady},
		{id: "missing", fixture: toneFixture, status: StatusError},
	} {
		t.Run(tc.id, func(t *testing.T) {
			t.Setenv("MUSIC_MANAGER_TEST_RAW_FIXTURE", tc.fixture)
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
			request := httptest.NewRequest(http.MethodGet, "/downloads", nil)
			request = request.WithContext(auth.WithPrincipal(request.Context(), &auth.Principal{ID: env.AdminUserID, Email: "admin@example.test", Role: "admin"}))
			NewModule(queue).ListJobs(response, request)
			var jobs []struct {
				Tracks []struct {
					ConvertedPath *string         `json:"converted_path"`
					Legacy        json.RawMessage `json:"audio_quality"`
					Source        *struct {
						Codec   string `json:"source_codec"`
						Bitrate int    `json:"source_bitrate"`
						Rolloff *int   `json:"spectral_rolloff_hz"`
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
			if got.ConvertedPath == nil {
				t.Fatalf("expected converted_path for %s", tc.id)
			}
			convertedAbs, err := env.TmpSandbox.Resolve(*got.ConvertedPath, false)
			if err != nil {
				t.Fatal(err)
			}
			assertConvertedMP3_320CBR44100(t, ffprobe, convertedAbs)

			if tc.id == "partial" {
				if got.Source == nil || got.Source.Codec != "mp3" || got.Source.Bitrate != 128000 || got.Source.Rolloff != nil {
					t.Fatalf("partial source audio = %+v, want MP3 128000 with omitted spectral_rolloff_hz", got.Source)
				}
				return
			}
			if got.Source == nil || got.Source.Codec != "mp3" || got.Source.Bitrate != 160000 ||
				got.Source.Rolloff == nil || *got.Source.Rolloff < 1900 || *got.Source.Rolloff > 2200 {
				t.Fatalf("source audio = %+v, want MP3 160 kbps with rolloff near 2 kHz", got.Source)
			}
			t.Logf("queue reported MP3 %d kbps, rolloff %d Hz", got.Source.Bitrate/1000, *got.Source.Rolloff)
		})
	}
}

func TestSourceQuality_DL02_OnlySelectedTracksQueued(t *testing.T) {
	env := testkit.NewEnv(t)
	deezerAlbum := resolver.DeezerAlbum{
		ID:          302127,
		Title:       "Discovery",
		ReleaseDate: "2001-03-12",
		Artist:      resolver.DeezerArtist{Name: "Daft Punk"},
		Tracks: &resolver.DeezerTrackList{
			Data: []resolver.DeezerTrack{
				{ID: 101, Title: "One More Time", Duration: 320, TrackPosition: 1, DiskNumber: 1, Artist: resolver.DeezerArtist{Name: "Daft Punk"}},
				{ID: 102, Title: "Aerodynamic", Duration: 210, TrackPosition: 2, DiskNumber: 1, Artist: resolver.DeezerArtist{Name: "Daft Punk"}},
				{ID: 103, Title: "Digital Love", Duration: 301, TrackPosition: 3, DiskNumber: 1, Artist: resolver.DeezerArtist{Name: "Daft Punk"}},
			},
		},
	}
	env.MockHTTP.RegisterJSON("https://api.deezer.com/album/302127", http.StatusOK, deezerAlbum)

	deezerClient := resolver.NewDeezerClient(env.MockHTTP)
	sourceRes := resolver.NewSourceResolver(deezerClient, nil, "")
	repo := NewRepository(env.DB.Conn())
	svc := NewService(ServiceConfig{
		Repo:          repo,
		Resolver:      sourceRes,
		TmpSandbox:    env.TmpSandbox,
		MusicSandbox:  env.MusicSandbox,
		MaxConcurrent: 1,
	})

	const albumURL = "https://www.deezer.com/album/302127"
	preview, err := svc.PreflightRelease(t.Context(), albumURL, "deezer")
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if len(preview.Tracks) != 3 {
		t.Fatalf("preflight tracks = %d, want 3", len(preview.Tracks))
	}

	job, err := svc.CreateJobWithOptions(t.Context(), albumURL, "deezer", JobOptions{
		PreflightID:          preview.PreflightID,
		SelectedTrackIndices: []int{1}, // only "Aerodynamic"
		SkipExisting:         true,
	})
	if err != nil {
		t.Fatalf("create job with options: %v", err)
	}

	svc.executeJob(t.Context(), job)
	snap := job.Snapshot()
	if len(snap.Tracks) != 1 {
		t.Fatalf("executed tracks = %d (%+v), want only 1 selected track", len(snap.Tracks), snap.Tracks)
	}
	if snap.Tracks[0].Title != "Aerodynamic" {
		t.Fatalf("selected track title = %q, want %q", snap.Tracks[0].Title, "Aerodynamic")
	}

	loaded, err := repo.GetJob(t.Context(), job.ID)
	if err != nil || loaded == nil {
		t.Fatalf("reload job: %v", err)
	}
	if len(loaded.Tracks) != 1 || loaded.Tracks[0].Title != "Aerodynamic" {
		t.Fatalf("persisted tracks = %+v, want only Aerodynamic", loaded.Tracks)
	}
}

func TestSourceQuality_DL05_SwitchSourceClearsAndRemeasures(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is required")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is required")
	}
	fixture := filepath.Join(t.TempDir(), "new_source.mp3")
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
	if err := os.Remove(filepath.Join(mockDir, "ffprobe")); err != nil {
		t.Fatal(err)
	}

	env := testkit.NewEnv(t)
	repo := NewRepository(env.DB.Conn())
	svc := NewService(ServiceConfig{
		Repo:          repo,
		TmpSandbox:    env.TmpSandbox,
		MusicSandbox:  env.MusicSandbox,
		MaxConcurrent: 1,
	})
	svc.PauseQueue()

	t.Run("SwitchTrackVersion", func(t *testing.T) {
		job := &Job{
			ID:     "dl05-track-switch",
			Status: StatusReady,
			URL:    "https://www.deezer.com/album/55",
			Tracks: []resolver.ResolvedTrack{{
				TrackID:        "dl05-tr-1",
				TrackNumber:    1,
				DiscNumber:     1,
				Title:          "Switched Track",
				Artist:         "Artist",
				Album:          "Album",
				AlbumArtist:    "Artist",
				Duration:       2,
				AudioSourceURL: "https://soundcloud.com/old/source",
				Status:         "ready",
				SourceAudio: &resolver.SourceAudioMetrics{
					SourceCodec:       "aac",
					SourceBitrate:     128000,
					SpectralRolloffHz: 15500,
				},
			}},
		}
		if err := repo.CreateJob(t.Context(), job); err != nil {
			t.Fatal(err)
		}
		svc.AddJob(job)

		if _, err := svc.SwitchTrackVersion(t.Context(), "dl05-tr-1", "https://soundcloud.com/new/source", resolver.PolicyRelease); err != nil {
			t.Fatalf("SwitchTrackVersion: %v", err)
		}
		// Before re-processing, stale metrics must be cleared.
		if snap := job.Snapshot(); snap.Tracks[0].SourceAudio != nil {
			t.Fatalf("expected stale source_audio cleared on SwitchTrackVersion, got %+v", snap.Tracks[0].SourceAudio)
		}
		persisted, err := repo.GetJob(t.Context(), job.ID)
		if err != nil || persisted.Tracks[0].SourceAudio != nil {
			t.Fatalf("expected stale source_audio cleared in SQLite, got %+v (err=%v)", persisted, err)
		}

		// After processing the newly selected source, new metrics appear.
		svc.executeJob(t.Context(), job)
		snap := job.Snapshot()
		if snap.Status != StatusReady {
			t.Fatalf("status = %s, want READY (err=%v)", snap.Status, snap.Error)
		}
		got := snap.Tracks[0].SourceAudio
		if got == nil || got.SourceCodec != "mp3" || got.SourceBitrate != 160000 ||
			got.SpectralRolloffHz < 1900 || got.SpectralRolloffHz > 2200 {
			t.Fatalf("new source_audio = %+v, want MP3 160 kbps with rolloff near 2 kHz", got)
		}
	})

	t.Run("SwitchReleaseSource", func(t *testing.T) {
		job := &Job{
			ID:     "dl05-release-switch",
			Status: StatusError,
			URL:    "https://www.deezer.com/album/56",
			Tracks: []resolver.ResolvedTrack{{
				TrackID:        "dl05-rel-1",
				TrackNumber:    1,
				DiscNumber:     1,
				Title:          "Release Track",
				Artist:         "Artist",
				Album:          "Album",
				AlbumArtist:    "Artist",
				Duration:       2,
				AudioSourceURL: "https://soundcloud.com/old/rel",
				Status:         "ready",
				SourceAudio: &resolver.SourceAudioMetrics{
					SourceCodec:       "opus",
					SourceBitrate:     96000,
					SpectralRolloffHz: 14000,
				},
			}},
		}
		if err := repo.CreateJob(t.Context(), job); err != nil {
			t.Fatal(err)
		}
		svc.AddJob(job)

		if _, err := svc.SwitchReleaseSource(t.Context(), SwitchReleaseSourceRequest{
			JobID:        job.ID,
			TrackMapping: map[int]string{0: "https://soundcloud.com/new/rel"},
		}); err != nil {
			t.Fatalf("SwitchReleaseSource: %v", err)
		}
		if snap := job.Snapshot(); snap.Tracks[0].SourceAudio != nil {
			t.Fatalf("expected stale source_audio cleared on SwitchReleaseSource, got %+v", snap.Tracks[0].SourceAudio)
		}

		svc.executeJob(t.Context(), job)
		snap := job.Snapshot()
		if snap.Status != StatusReady {
			t.Fatalf("status = %s, want READY (err=%v)", snap.Status, snap.Error)
		}
		got := snap.Tracks[0].SourceAudio
		if got == nil || got.SourceCodec != "mp3" || got.SourceBitrate != 160000 ||
			got.SpectralRolloffHz < 1900 || got.SpectralRolloffHz > 2200 {
			t.Fatalf("new source_audio = %+v, want MP3 160 kbps with rolloff near 2 kHz", got)
		}
	})
}

func TestSourceQuality_DL07_CancelAndTimeout(t *testing.T) {
	mockDir := setupFeatureMockMediaBinaries(t)
	// Replace mock yt-dlp with a standalone ELF binary that blocks until killed
	// by context cancellation or timeout (ValidateRuntime requires an ELF binary).
	slowSrc := filepath.Join(mockDir, "slow_ytdlp.go")
	if err := os.WriteFile(slowSrc, []byte(`package main

import "time"

func main() {
	time.Sleep(10 * time.Second)
}
`), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(mockDir, "yt-dlp"), slowSrc).CombinedOutput(); err != nil {
		t.Fatalf("compile slow mock yt-dlp: %v: %s", err, string(out))
	}

	env := testkit.NewEnv(t)
	repo := NewRepository(env.DB.Conn())
	svc := NewService(ServiceConfig{Repo: repo, TmpSandbox: env.TmpSandbox, MusicSandbox: env.MusicSandbox})

	for _, tc := range []struct {
		name string
		make func() (context.Context, context.CancelFunc)
	}{
		{
			name: "cancelled",
			make: func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(t.Context())
				go func() {
					time.Sleep(100 * time.Millisecond)
					cancel()
				}()
				return ctx, cancel
			},
		},
		{
			name: "timeout",
			make: func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(t.Context(), 120*time.Millisecond)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := tc.make()
			defer cancel()

			track := resolver.ResolvedTrack{TrackID: "dl07-" + tc.name, TrackNumber: 1, Title: "Slow", Duration: 2}
			selectManualSource(&track, "https://soundcloud.com/fixture/slow", resolver.PolicyRelease)
			job := &Job{ID: "dl07-" + tc.name, Tracks: []resolver.ResolvedTrack{track}}

			done := make(chan struct{})
			start := time.Now()
			go func() {
				svc.executeJob(ctx, job)
				close(done)
			}()

			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatalf("executeJob did not terminate promptly on %s", tc.name)
			}
			elapsed := time.Since(start)
			if elapsed < 80*time.Millisecond || elapsed > 2*time.Second {
				t.Fatalf("executeJob elapsed %v on %s (expected cancellation/timeout around 100-120ms)", elapsed, tc.name)
			}

			snap := job.Snapshot()
			if snap.Status == StatusReady {
				t.Fatalf("expected non-ready status after %s, got %s", tc.name, snap.Status)
			}
			if len(snap.Tracks) != 1 || snap.Tracks[0].SourceAudio != nil {
				t.Fatalf("expected no source_audio after %s, got %+v", tc.name, snap.Tracks)
			}
			if snap.Error != nil && strings.Contains(*snap.Error, mockDir) {
				t.Fatalf("error leaked temp path: %s", *snap.Error)
			}
		})
	}
}
