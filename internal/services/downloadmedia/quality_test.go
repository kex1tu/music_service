package downloadmedia

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"music-manager/internal/core/sandbox"
)

func TestAnalyzeSourceAudio_ShortSourceStartsAtZero(t *testing.T) {
	binDir := t.TempDir()
	binSandbox, err := sandbox.NewPathSandbox(binDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = binSandbox.Close() })
	ffprobe := `#!/bin/sh
printf '%s\n' '{"streams":[{"codec_name":"mp3","bit_rate":"160000"}],"format":{"duration":"2.0"}}'
`
	ffmpeg := `#!/bin/sh
while [ "$#" -gt 1 ] && [ "$1" != '-ss' ]; do shift; done
[ "$2" = '0' ] || exit 1
printf '%s\n' 'lavfi.aspectralstats.1.rolloff=2000'
`
	for name, script := range map[string]string{"ffprobe": ffprobe, "ffmpeg": ffmpeg} {
		path, err := binSandbox.Resolve(name, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	got := AnalyzeSourceAudio(t.Context(), filepath.Join(t.TempDir(), "short.mp3"))
	if got == nil || got.SpectralRolloffHz != 2000 {
		t.Fatalf("source audio = %+v, want the rolloff measured from the start", got)
	}
}

func TestAnalyzeSourceAudio_Silence(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required", tool)
		}
	}
	path := filepath.Join(t.TempDir(), "silent.wav")
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:d=0.5", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate silent WAV: %v: %s", err, out)
	}
	got := AnalyzeSourceAudio(t.Context(), path)
	if got == nil || got.SourceCodec != "pcm_s16le" || got.SourceBitrate != 1411200 || got.SpectralRolloffHz != 0 {
		t.Fatalf("source audio = %+v, want WAV stream metadata and no spectral rolloff", got)
	}
}

func TestSourceAudioMatchesTranscodedStream(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required", tool)
		}
	}
	tempDir := t.TempDir()
	tempSandbox, err := sandbox.NewPathSandbox(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tempSandbox.Close() })
	input, err := tempSandbox.Resolve("two-streams.mka", false)
	if err != nil {
		t.Fatal(err)
	}
	output, err := tempSandbox.Resolve("track.mp3", false)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "aevalsrc=0|0.2*sin(2*PI*3500*t):s=44100:d=0.5",
		"-f", "lavfi", "-i", "sine=frequency=8000:duration=0.5",
		"-map", "0:a", "-map", "1:a", "-c:a:0", "flac", "-c:a:1", "aac", "-ac:a:1", "2",
		"-disposition:a:0", "0", "-disposition:a:1", "default", input)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate two-stream fixture: %v: %s", err, data)
	}

	source := AnalyzeSourceAudio(t.Context(), input)
	if source == nil || source.SourceCodec != "flac" || source.SpectralRolloffHz < 3300 || source.SpectralRolloffHz > 3800 {
		t.Fatalf("source metrics = %+v, want the first stream's right-channel tone at 3500 Hz", source)
	}
	if err := TranscodeToMP3(t.Context(), input, output); err != nil {
		t.Fatal(err)
	}
	converted := AnalyzeSourceAudio(t.Context(), output)
	if converted == nil || converted.SourceCodec != "mp3" || converted.SourceBitrate != 320000 ||
		converted.SpectralRolloffHz < 3300 || converted.SpectralRolloffHz > 3800 {
		t.Fatalf("converted metrics = %+v, want MP3 at 320 kbps with the first stream's tone", converted)
	}
}
