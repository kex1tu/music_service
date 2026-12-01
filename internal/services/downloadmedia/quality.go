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

	probe := mediaexec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "a:0",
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

const rolloffKey = "lavfi.aspectralstats.1.rolloff"

// measureSpectralRolloff returns the 90th percentile of the first channel's
// frame rolloff on a five-second excerpt. Skip the seek if it would pass the end of the file.
func measureSpectralRolloff(ctx context.Context, input string, duration float64) int {
	const sampleOffset = 15
	starts := []string{strconv.Itoa(sampleOffset), "0"}
	if duration > 0 && duration <= sampleOffset {
		starts = starts[1:]
	}
	for _, start := range starts {
		cmd := mediaexec.CommandContext(ctx, "ffmpeg", "-v", "error", "-ss", start, "-t", "5", "-i", input,
			"-map", "0:a:0", "-af", "aspectralstats=measure=rolloff,ametadata=print:key="+rolloffKey+":file=-",
			"-f", "null", "-")
		data, err := cmd.Output()
		if err != nil {
			return 0
		}
		var values []float64
		scanner := bufio.NewScanner(bytes.NewReader(data))
		for scanner.Scan() {
			value, ok := strings.CutPrefix(scanner.Text(), rolloffKey+"=")
			if !ok {
				continue
			}
			if hz, err := strconv.ParseFloat(value, 64); err == nil && hz > 0 && !math.IsInf(hz, 0) {
				values = append(values, hz)
			}
		}
		if len(values) > 0 && scanner.Err() == nil {
			sort.Float64s(values)
			return int(math.Round(values[len(values)*9/10]))
		}
	}
	return 0
}
