package audit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
)

func (s *Service) GetTagIssues(ctx context.Context, filter string, limit int) (*TagIssuesResponse, error) {
	tracks, err := s.repo.GetTracksForTagAudit(ctx)
	if err != nil {
		return nil, err
	}

	var issues []TagIssue
	totalCount := 0
	safeCount := 0

	for _, t := range tracks {
		item := analyzeTrackIssues(t.ID, t.FilePath, t.Title, t.Artist, t.Album, t.Year, t.TrackNumber, t.Duration, t.AlbumArtist)
		if item == nil {
			continue
		}

		if filter != "" && filter != "all" {
			matched := false
			if filter == "safe" || filter == "safe_autofix" {
				matched = (item.Severity == "safe_autofix")
			} else if filter == "review" || filter == "review_needed" {
				matched = (item.Severity == "review_needed")
			} else {
				for _, iss := range item.Issues {
					if iss == filter {
						matched = true
						break
					}
					if filter == "missing_tags" && (iss == "missing_year" || iss == "missing_album") {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}

		totalCount++
		if item.Severity == "safe_autofix" {
			safeCount++
		}
		if limit <= 0 || len(issues) < limit {
			// Bind proposals on the visible page to actual full file tags.
			if limit > 0 && s.musicSandbox != nil {
				if full, err := s.musicSandbox.Resolve(t.FilePath, false, sandbox.LiteralPath); err == nil {
					if tags, err := id3.ReadTags(full, t.FilePath); err == nil {
						actual := analyzeTrackIssues(t.ID, t.FilePath, tags.Title, tags.Artist, tags.Album, tags.Year, tags.TrackNumber, tags.Duration, tags.AlbumArtist)
						if actual != nil && actual.Title == item.Title && actual.Artist == item.Artist && actual.Album == item.Album && actual.Severity == item.Severity && reflect.DeepEqual(actual.Issues, item.Issues) && reflect.DeepEqual(actual.Proposed, item.Proposed) {
							item.TagVersion = tagVersion(tags)
						}
					}
				}
			}
			issues = append(issues, *item)
		}
	}

	return &TagIssuesResponse{
		Issues:     issues,
		TotalCount: totalCount,
		SafeCount: safeCount,
	}, nil
}

func (s *Service) FixTagIssue(ctx context.Context, req FixTagIssueRequest) (*id3.TrackTags, error) {
	if s.musicSandbox == nil {
		return nil, errors.New("music sandbox not initialized")
	}

	fullPath, err := s.musicSandbox.Resolve(req.Path, false, sandbox.LiteralPath)
	if err != nil {
		if errors.Is(err, sandbox.ErrPathTraversal) {
			return nil, ErrSandboxViolation
		}
		return nil, fmt.Errorf("%w: %v", ErrFileNotFound, err)
	}

	return s.mutateLibraryTags(ctx, fullPath, req.Path, nil, func(tags *id3.TrackTags) error {
		if (req.requireVersion || req.ExpectedVersion != "") && req.ExpectedVersion != tagVersion(tags) {
			return ErrAuditConflict
		}
		if strings.TrimSpace(req.Title) != "" {
			tags.Title = strings.TrimSpace(req.Title)
		}
		if strings.TrimSpace(req.Artist) != "" {
			tags.Artist = strings.TrimSpace(req.Artist)
		}
		if strings.TrimSpace(req.Album) != "" {
			tags.Album = strings.TrimSpace(req.Album)
		}
		if tags.AlbumArtist == "" && strings.TrimSpace(req.AlbumArtist) != "" {
			tags.AlbumArtist = strings.TrimSpace(req.AlbumArtist)
		}
		if req.Year > 0 {
			tags.Year = req.Year
		}
		return nil
	})
}

func (s *Service) FixSafeTagIssues(ctx context.Context) (*FixBatchResponse, error) {
	report, err := s.GetTagIssues(ctx, "safe_autofix", 0)
	if err != nil {
		return nil, err
	}

	fixedCount := 0
	var errs []string

	for _, item := range report.Issues {
		fullPath, err := s.musicSandbox.Resolve(item.FilePath, false, sandbox.LiteralPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", item.FilePath, err))
			continue
		}

		_, err = s.mutateLibraryTags(ctx, fullPath, item.FilePath, nil, func(tags *id3.TrackTags) error {
			actual := analyzeTrackIssues(item.ID, item.FilePath, tags.Title, tags.Artist, tags.Album, tags.Year, tags.TrackNumber, tags.Duration, tags.AlbumArtist)
			if actual == nil || actual.Severity != "safe_autofix" {
				return ErrAuditConflict
			}
			if actual.Proposed.Title != "" {
				tags.Title = actual.Proposed.Title
			}
			if actual.Proposed.Artist != "" {
				tags.Artist = actual.Proposed.Artist
			}
			if tags.AlbumArtist == "" && actual.Proposed.AlbumArtist != "" {
				tags.AlbumArtist = actual.Proposed.AlbumArtist
			}
			return nil
		})
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", item.FilePath, err))
			continue
		}

		fixedCount++
	}

	return &FixBatchResponse{
		Success:    len(errs) == 0,
		FixedCount: fixedCount,
		TotalFound: len(report.Issues),
		Errors:     errs,
	}, nil
}

func (s *Service) FixSelectedTagIssues(ctx context.Context, items []FixTagIssueRequest) (*FixBatchResponse, error) {
	fixedCount := 0
	var errs []string

	for _, it := range items {
		if it.Path == "" {
			errs = append(errs, "missing path")
			continue
		}
		it.requireVersion = true
		_, err := s.FixTagIssue(ctx, it)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", it.Path, err))
		} else {
			fixedCount++
		}
	}

	return &FixBatchResponse{
		Success:    len(errs) == 0,
		FixedCount: fixedCount,
		TotalFound: len(items),
		Errors:     errs,
	}, nil
}

func (s *Service) FixAllTagIssues(ctx context.Context) (*FixBatchResponse, error) {
	report, err := s.GetTagIssues(ctx, "all", 0)
	if err != nil {
		return nil, err
	}

	fixedCount := 0
	var errs []string

	for _, item := range report.Issues {
		fullPath, err := s.musicSandbox.Resolve(item.FilePath, false, sandbox.LiteralPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", item.FilePath, err))
			continue
		}

		_, err = s.mutateLibraryTags(ctx, fullPath, item.FilePath, nil, func(tags *id3.TrackTags) error {
			actual := analyzeTrackIssues(item.ID, item.FilePath, tags.Title, tags.Artist, tags.Album, tags.Year, tags.TrackNumber, tags.Duration, tags.AlbumArtist)
			if actual == nil {
				return ErrAuditConflict
			}
			if actual.Proposed.Title != "" {
				tags.Title = actual.Proposed.Title
			}
			if actual.Proposed.Artist != "" {
				tags.Artist = actual.Proposed.Artist
			}
			if tags.AlbumArtist == "" && actual.Proposed.AlbumArtist != "" {
				tags.AlbumArtist = actual.Proposed.AlbumArtist
			}
			if actual.Proposed.Album != "" {
				tags.Album = actual.Proposed.Album
			}
			if actual.Proposed.Year > 0 && tags.Year == 0 {
				tags.Year = actual.Proposed.Year
			}
			return nil
		})
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", item.FilePath, err))
			continue
		}

		fixedCount++
	}

	return &FixBatchResponse{
		Success:    len(errs) == 0,
		FixedCount: fixedCount,
		TotalFound: len(report.Issues),
		Errors:     errs,
	}, nil
}

func (s *Service) writeLibraryTags(ctx context.Context, fullPath string, tags id3.TrackTags, cover *id3.CoverInfo) error {
	write := func() error {
		if err := id3.WriteTags(fullPath, tags, cover); err != nil {
			return fmt.Errorf("failed to write tags: %w", err)
		}
		return nil
	}
	if s.trackIndex != nil {
		return s.trackIndex.ChangeTrack(ctx, fullPath, fullPath, false, write)
	}
	if err := write(); err != nil {
		return err
	}
	if s.scanner != nil {
		relative, _ := s.musicSandbox.ToRelative(fullPath)
		return s.scanner.IndexFile(fullPath, relative)
	}
	return nil
}


// mutateLibraryTags reads current metadata inside the shared index change lock.
// The callback must not perform remote I/O or call the index recursively.
func (s *Service) mutateLibraryTags(ctx context.Context, fullPath, relPath string, cover *id3.CoverInfo, mutate func(*id3.TrackTags) error) (*id3.TrackTags, error) {
	var tags *id3.TrackTags
	change := func() error {
		info, err := safefs.Stat(fullPath)
		if err != nil || !info.Mode().IsRegular() {
			return ErrFileNotFound
		}
		tags, err = id3.ReadTags(fullPath, relPath)
		if err != nil {
			return err
		}
		if err := mutate(tags); err != nil {
			return err
		}
		return id3.WriteTags(fullPath, *tags, cover)
	}
	index := s.trackIndex
	if index == nil {
		index, _ = s.scanner.(organizer.TrackChanger)
	}
	if index != nil {
		err := index.ChangeTrack(ctx, fullPath, fullPath, false, change)
		if err != nil {
			return nil, err
		}
		return tags, nil
	}
	if err := change(); err != nil {
		return nil, err
	}
	if s.scanner != nil {
		if err := s.scanner.IndexFile(fullPath, relPath); err != nil {
			return nil, err
		}
	}
	return tags, nil
}

// tagVersion binds the actual metadata shown to the user to the locked write.
func tagVersion(tags *id3.TrackTags) string {
	data, _ := json.Marshal(tags)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
