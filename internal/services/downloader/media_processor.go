package downloader

import (
	"context"

	"music-manager/internal/services/downloadmedia"
)

func (s *Service) downloadAndValidateRawStream(ctx context.Context, sourceURL, outputTemplate string, expectedDurationSec int, onProgress func(float64)) (string, error) {
	return downloadmedia.DownloadAndValidateAudio(ctx, s.cookiesPath, sourceURL, outputTemplate, expectedDurationSec, onProgress)
}

func (s *Service) transcodeToMP3(ctx context.Context, inputRaw, outputMP3 string) error {
	return downloadmedia.TranscodeToMP3(ctx, inputRaw, outputMP3)
}

func (s *Service) downloadCover(ctx context.Context, coverURL string) ([]byte, error) {
	return downloadmedia.DownloadCover(ctx, s.client, coverURL)
}
