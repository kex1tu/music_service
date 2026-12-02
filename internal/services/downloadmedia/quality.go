package downloadmedia

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"music-manager/internal/core/mediaexec"
	"music-manager/internal/services/resolver"
)

// AnalyzeSourceAudio reads the first audio stream before it is transcoded.
// An unavailable probe yields nil. A failed spectral measurement leaves the
// successfully probed codec and bitrate available to the caller.
func AnalyzeSourceAudio(ctx context.Context, input string) *resolver.SourceAudioMetrics {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	probe := mediaexec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", sourceAudioStream,
		"-show_entries", "stream=codec_name,bit_rate:format=duration", "-of", "json", "-i", input)
	data, err := probe.Output()
	if err != nil {
		return nil
	}
	var result struct {
		ffprobeFormatDurationOutput
		Streams []struct {
			Codec   string `json:"codec_name"`
			Bitrate string `json:"bit_rate"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(data, &result); err != nil || len(result.Streams) == 0 {
		return nil
	}
	stream := result.Streams[0]
	codec := strings.ToLower(strings.TrimSpace(stream.Codec))
	if codec == "" || codec == "unknown" {
		return nil
	}
	bitrate, err := strconv.Atoi(stream.Bitrate)
	if err != nil || bitrate < 0 {
		bitrate = 0
	}
	duration, _ := strconv.ParseFloat(strings.TrimSpace(result.Format.Duration), 64)
	return &resolver.SourceAudioMetrics{
		SourceCodec:       codec,
		SourceBitrate:     bitrate,
		SpectralRolloffHz: measureSpectralRolloff(ctx, input, duration),
	}
}

// measureSpectralRolloff takes the maximum channel rolloff in each frame,
// then returns the 90th percentile across non-silent frames of a five-second excerpt.
func measureSpectralRolloff(ctx context.Context, input string, duration float64) int {
	const sampleOffset = 15
	starts := []string{strconv.Itoa(sampleOffset), "0"}
	if duration > 0 && duration <= sampleOffset {
		starts = starts[1:]
	}
	for _, start := range starts {
		cmd := mediaexec.CommandContext(ctx, "ffmpeg", "-v", "error", "-ss", start, "-t", "5", "-i", input,
			"-map", "0:"+sourceAudioStream, "-af", "aspectralstats=measure=rolloff,ametadata=print:file=-",
			"-f", "null", "-")
		data, err := cmd.Output()
		if err != nil {
			return 0
		}
		var values []float64
		var frameMax float64
		scanner := bufio.NewScanner(bytes.NewReader(data))
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "frame:") {
				if frameMax > 0 {
					values = append(values, frameMax)
					frameMax = 0
				}
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if !ok || !strings.HasPrefix(key, "lavfi.aspectralstats.") || !strings.HasSuffix(key, ".rolloff") {
				continue
			}
			if hz, err := strconv.ParseFloat(value, 64); err == nil && hz > frameMax && !math.IsInf(hz, 0) {
				frameMax = hz
			}
		}
		if frameMax > 0 {
			values = append(values, frameMax)
		}
		if len(values) > 0 && scanner.Err() == nil {
			sort.Float64s(values)
			return int(math.Round(values[len(values)*9/10]))
		}
	}
	return 0
}
