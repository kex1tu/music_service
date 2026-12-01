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
