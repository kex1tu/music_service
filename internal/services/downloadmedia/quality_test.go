package downloadmedia

import (
	"os/exec"
	"path/filepath"
	"testing"
)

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
