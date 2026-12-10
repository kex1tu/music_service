package audit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
)

// tagAuditMetadata caches only metadata, never a write authorization/version.
// A report uses its own immutable cache snapshot; concurrent requests can
// replace the cache but cannot mutate an earlier report's snapshot.
type tagAuditMetadata struct {
	info os.FileInfo
	tags id3.TrackTags
}

func sameTagAuditFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() &&
		a.ModTime().Equal(b.ModTime()) && a.Mode() == b.Mode()
}

func readTagAuditMetadata(ctx context.Context, full, rel string, cached tagAuditMetadata) (tagAuditMetadata, bool, error) {
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return tagAuditMetadata{}, false, err
		}
		before, err := safefs.Stat(full)
		if errors.Is(err, os.ErrNotExist) || (err == nil && !before.Mode().IsRegular()) {
			return tagAuditMetadata{}, false, nil
		}
		if err != nil {
			return tagAuditMetadata{}, false, err
		}
		// The underlying stat data includes change time on Linux. An edit that
		// restores mtime/size must not reuse a cache entry from before the edit.
		if sameTagAuditFile(cached.info, before) && before.Sys() != nil && reflect.DeepEqual(cached.info.Sys(), before.Sys()) {
			return cached, true, nil
		}
		tags, err := id3.ReadMetadata(ctx, full, rel)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return tagAuditMetadata{}, false, err
		}
		after, err := safefs.Stat(full)
		if errors.Is(err, os.ErrNotExist) || (err == nil && !after.Mode().IsRegular()) {
			return tagAuditMetadata{}, false, nil
		}
		if err != nil {
			return tagAuditMetadata{}, false, err
		}
		if sameTagAuditFile(before, after) {
			// Store the pre-read stat, so even a change during the read which
			// preserves size/mtime invalidates the cache on the next request.
			return tagAuditMetadata{info: before, tags: *tags}, true, nil
		}
	}
	return tagAuditMetadata{}, false, ErrAuditConflict
}

func classifyTagAuditTrack(t TagAuditTrackDTO, tags *id3.TrackTags, duration float64) *TagIssue {
	if tags == nil {
		return analyzeTrackIssues(t.ID, t.FilePath, t.Title, t.Artist, t.Album, t.Year, t.TrackNumber, t.Duration, t.AlbumArtist)
	}
	trackNumber := tags.TrackNumber
	if !tags.HasTrackNumber {
		trackNumber = 0
	}
	return analyzeTrackIssues(t.ID, t.FilePath, tags.Title, tags.Artist, tags.Album, tags.Year, trackNumber, duration, tags.AlbumArtist)
}

func tagAuditMatches(item *TagIssue, filter string) bool {
	if item == nil {
		return false
	}
	switch filter {
	case "", "all":
		return true
	case "safe", "safe_autofix":
		return item.Severity == "safe_autofix"
	case "review", "review_needed":
		return item.Severity == "review_needed"
	default:
		for _, issue := range item.Issues {
			if issue == filter || (filter == "missing_tags" && (issue == "missing_year" || issue == "missing_album")) {
				return true
			}
		}
		return false
	}
}

func (s *Service) collectTagIssues(ctx context.Context, filter string, limit int, includeItems bool) (*TagIssuesResponse, error) {
	tracks, err := s.repo.GetTracksForTagAudit(ctx)
	if err != nil {
		return nil, err
	}
	s.tagAuditMu.Lock()
	previous := s.tagAuditCache
	s.tagAuditMu.Unlock()
	next := make(map[string]tagAuditMetadata, len(tracks))
	report := &TagIssuesResponse{}
	for _, track := range tracks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var item *TagIssue
		var full string
		if s.musicSandbox == nil {
			item = classifyTagAuditTrack(track, nil, track.Duration)
		} else {
			full, err = s.musicSandbox.Resolve(track.FilePath, false, sandbox.LiteralPath)
			if errors.Is(err, sandbox.ErrPathTraversal) {
				continue
			}
			if err != nil {
				return nil, err
			}
			metadata, exists, err := readTagAuditMetadata(ctx, full, track.FilePath, previous[track.FilePath])
			if err != nil {
				return nil, fmt.Errorf("tag audit %q: %w", track.FilePath, err)
			}
			if !exists {
				continue
			}
			next[track.FilePath] = metadata
			item = classifyTagAuditTrack(track, &metadata.tags, track.Duration)
		}
		if !tagAuditMatches(item, filter) {
			continue
		}
		// Only visible proposals need a full audio probe and write version.
		// Reclassify from that same read before counting or filtering the row.
		if includeItems && limit > 0 && len(report.Issues) < limit && s.musicSandbox != nil {
			tags, err := id3.ReadTagsContext(ctx, full, track.FilePath)
			if errors.Is(err, os.ErrNotExist) {
				delete(next, track.FilePath)
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("tag audit %q: %w", track.FilePath, err)
			}
			item = classifyTagAuditTrack(track, tags, tags.Duration)
			if !tagAuditMatches(item, filter) {
				continue
			}
			item.TagVersion = tagVersion(tags)
		}
		report.TotalCount++
		if item.Severity == "safe_autofix" {
			report.SafeCount++
		}
		if includeItems && (limit <= 0 || len(report.Issues) < limit) {
			report.Issues = append(report.Issues, *item)
		}
	}
	// Replacing the whole cache also evicts deleted index entries. Even if
	// another report completed first, the next request rechecks file identity.
	if s.musicSandbox != nil {
		s.tagAuditMu.Lock()
		s.tagAuditCache = next
		s.tagAuditMu.Unlock()
	}
	return report, nil
}
