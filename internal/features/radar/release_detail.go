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
	if raw.Valid && strings.TrimSpace(raw.String) != "" {
		tracks, reason := validateStoredTracklist(raw.String)
		if reason == "" && len(tracks) > 0 {
			result.Tracks, result.TracklistStatus = tracks, "available"
			return result, nil
		}
		if reason != "" { log.Printf("radar release %d: stored tracklist unavailable: %s", id, reason) }
	}
	// Older scans persisted release summaries without a tracklist. Fetch the
	// exact linked Deezer album only on detail view and persist a verified snapshot.
	if s.tracklists == nil || strings.TrimSpace(release.DeezerID) == "" { return result, nil }
	fetched, fetchErr := s.tracklists.GetReleaseTracklist(ctx, release.DeezerID, release.Title, release.ArtistName, release.TrackCount)
	if fetchErr != nil {
		log.Printf("radar release %d: could not confirm catalog tracklist: %v", id, fetchErr)
		return result, nil
	}
	encoded, err := json.Marshal(fetched)
	if err != nil { return result, nil }
	tracks, reason := validateStoredTracklist(string(encoded))
	if reason != "" || len(tracks) == 0 {
		log.Printf("radar release %d: fetched tracklist rejected: %s", id, reason)
		return result, nil
	}
	expectedRaw := ""
	if raw.Valid { expectedRaw = raw.String }
	if err := s.repo.SetRadarReleaseTracklist(ctx, id, expectedRaw, tracks); err != nil {
		// Another detail request may have won the same snapshot race.
		if current, currentRaw, readErr := s.repo.GetRadarReleaseDetail(ctx, id); readErr == nil && currentRaw.Valid {
			if saved, savedReason := validateStoredTracklist(currentRaw.String); savedReason == "" && len(saved) > 0 {
				result.RadarRelease = *current
				result.Tracks, result.TracklistStatus = saved, "available"
				return result, nil
			}
		}
		log.Printf("radar release %d: could not persist confirmed tracklist: %v", id, err)
		return result, nil
	}
	result.Tracks, result.TracklistStatus = tracks, "available"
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
