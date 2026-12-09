package radar

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"

	"music-manager/internal/db"
)

// GetReleaseDetail returns only a complete, validated stored tracklist.
func (s *Service) GetReleaseDetail(ctx context.Context, id int64) (*RadarReleaseDetail, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("repository unavailable")
	}
	release, raw, err := s.repo.GetRadarReleaseDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	result := &RadarReleaseDetail{
		RadarRelease:    *release,
		Tracks:          []db.CatalogTrack{},
		TracklistStatus: "unavailable",
		DownloadReceiptJobID: release.DownloadReceiptJobID,
	}
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return result, nil
	}
	tracks, reason := validateStoredTracklist(raw.String)
	if reason != "" {
		log.Printf("radar release %d: stored tracklist unavailable: %s", id, reason)
		return result, nil
	}
	if len(tracks) == 0 {
		return result, nil
	}
	result.Tracks = tracks
	result.TracklistStatus = "available"
	return result, nil
}

func validateStoredTracklist(raw string) ([]db.CatalogTrack, string) {
	var tracks []db.CatalogTrack
	if !strings.HasPrefix(strings.TrimSpace(raw), "[") || json.Unmarshal([]byte(raw), &tracks) != nil {
		return nil, "invalid JSON array"
	}
	if len(tracks) == 0 {
		return nil, ""
	}
	positions := make(map[db.TrackPosition]struct{}, len(tracks))
	for _, track := range tracks {
		if track.DiscNumber < 1 || track.TrackNumber < 1 || strings.TrimSpace(track.Title) == "" || track.Duration < 0 {
			return nil, "invalid track fields"
		}
		if _, exists := positions[track.TrackPosition]; exists {
			return nil, "duplicate track position"
		}
		positions[track.TrackPosition] = struct{}{}
	}
	slices.SortFunc(tracks, func(a, b db.CatalogTrack) int {
		if a.DiscNumber != b.DiscNumber {
			return cmp.Compare(a.DiscNumber, b.DiscNumber)
		}
		return cmp.Compare(a.TrackNumber, b.TrackNumber)
	})
	return tracks, ""
}
