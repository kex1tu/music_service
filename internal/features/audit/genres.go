package audit

import (
	"context"
	"fmt"
	"strings"

	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
)

func (s *Service) GetNonEnGenres(ctx context.Context) ([]NonEnGenreItem, error) {
	return s.repo.GetNonEnGenreTracks(ctx)
}

func (s *Service) RetagGenres(ctx context.Context, selected ...NonEnGenreItem) (*RetagGenresResponse, error) {
	items, err := s.repo.GetNonEnGenreTracks(ctx)
	if err != nil {
		return nil, err
	}

	if len(selected) > 0 {
		var matching []NonEnGenreItem
		for _, item := range items {
			if item.Path == selected[0].Path && strings.EqualFold(item.CurrentGenre, selected[0].CurrentGenre) {
				matching = append(matching, item)
			}
		}
		if len(matching) != 1 {
			return nil, ErrAuditConflict
		}
		items = matching
	}

	var updatedItems []NonEnGenreItem
	var errs []string
	updatedCount := 0

	for _, t := range items {
		canon := t.CanonicalGenre
		if canon == "" {
			normRes := id3.AnalyzeAndNormalizeGenre(t.CurrentGenre)
			canon = normRes.CanonicalGenre
		}
		if canon == "" {
			canon = t.CurrentGenre
		}

		fullPath, err := s.musicSandbox.Resolve(t.Path, false, sandbox.LiteralPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("invalid path %s: %v", t.Path, err))
			continue
		}

		currentTags, err := s.mutateLibraryTags(ctx, fullPath, t.Path, nil, func(tags *id3.TrackTags) error {
			// Replace one assignment on the current file, not a stale snapshot.
			parts := id3.ParseGenres(tags.Genre)
			replacement := id3.ParseGenres(canon)
			var merged []string
			matched := false
			for _, part := range parts {
				if strings.EqualFold(part, t.CurrentGenre) {
					matched = true
					merged = append(merged, replacement...)
				} else {
					merged = append(merged, part)
				}
			}
			if !matched || len(replacement) == 0 || strings.EqualFold(t.CurrentGenre, canon) {
				return ErrAuditConflict
			}
			tags.Genre = id3.FormatGenres(merged)
			return nil
		})
		if err != nil {
			if len(selected) > 0 {
				return nil, err
			}
			errs = append(errs, fmt.Sprintf("write genre %q in %s: %v", t.CurrentGenre, t.Path, err))
			continue
		}

		if s.trackIndex == nil && s.scanner == nil && s.db != nil {
			var trackID int64
			err := s.db.QueryRowContext(ctx, "SELECT id FROM tracks WHERE file_path = ?", t.Path).Scan(&trackID)
			if err == nil {
				err = s.repo.RetagTrackGenre(ctx, trackID, currentTags.Genre)
			}
			if err != nil {
				errs = append(errs, fmt.Sprintf("index %s: %v", t.Path, err))
				continue
			}
		}

		updatedCount++
		updatedItems = append(updatedItems, NonEnGenreItem{
			Path:           t.Path,
			CurrentGenre:   t.CurrentGenre,
			CanonicalGenre: canon,
			IsAutoFixed:    true,
		})
	}

	return &RetagGenresResponse{
		Success:      len(errs) == 0,
		UpdatedCount: updatedCount,
		TotalChecked: len(items),
		Items:        updatedItems,
		Errors:       errs,
	}, nil
}
