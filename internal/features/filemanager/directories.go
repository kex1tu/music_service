package filemanager

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

// DirectorySearchItem names one physical directory below MUSIC_DIR.
type DirectorySearchItem struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	TrackCount int    `json:"track_count"`
}

// DirectorySearchResponse is a stable page of matching physical directories.
type DirectorySearchResponse struct {
	Items  []DirectorySearchItem `json:"items"`
	Total  int                   `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

type directoryMatch struct {
	item    DirectorySearchItem
	modTime time.Time
	size    int64
}

func compareDirectoryPaths(a, b DirectorySearchItem) int {
	if c := strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path)); c != 0 {
		return c
	}
	return strings.Compare(a.Path, b.Path)
}

// SearchDirectories searches the filesystem rather than the metadata index, so
// empty directories are included and every returned path exists on disk.
func (s *Service) SearchDirectories(ctx context.Context, query string, limit, offset int) (*DirectorySearchResponse, error) {
	return s.searchDirectories(ctx, query, limit, offset, "name")
}

// searchDirectories sorts all matches before pagination. The existing filesystem
// walk also gathers recursive MP3 counts, so no additional directory walks or
// per-result API requests are needed. Size means the total bytes of those MP3s.
func (s *Service) searchDirectories(ctx context.Context, query string, limit, offset int, sortKey string) (*DirectorySearchResponse, error) {
	if s.musicSandbox == nil {
		return nil, ErrSandboxViolation
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 1000000 {
		return nil, errors.New("invalid directory search page")
	}
	root, err := s.musicSandbox.Resolve("", true)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(query)
	if sortKey != "name" && sortKey != "date" && sortKey != "size" {
		return nil, errors.New("invalid directory search sort")
	}
	matches := make(map[string]*directoryMatch)
	err = safefs.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if !entry.IsDir() {
			if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") || !strings.EqualFold(filepath.Ext(entry.Name()), ".mp3") {
				return nil
			}
			rel, err := s.musicSandbox.ToRelative(path)
			if err != nil {
				return nil
			}
			// A file outside matching directories cannot affect the result.
			if !strings.Contains(strings.ToLower(filepath.ToSlash(filepath.Dir(rel))), needle) {
				return nil
			}
			if _, err := s.musicSandbox.Resolve(rel, false, sandbox.LiteralPath); err != nil {
				return nil
			}
			var size int64
			if sortKey == "size" {
				info, err := entry.Info()
				if err != nil {
					return err
				}
				size = info.Size()
			}
			for dir := filepath.Dir(rel); dir != "." && dir != "" && dir != "/"; dir = filepath.Dir(dir) {
				if match := matches[filepath.ToSlash(dir)]; match != nil {
					match.item.TrackCount++
					match.size += size
				}
			}
			return nil
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == "tmp" || name == "tmp_downloads" {
			return filepath.SkipDir
		}
		rel, err := s.musicSandbox.ToRelative(path)
		if err != nil {
			return filepath.SkipDir
		}
		// LiteralPath preserves real names that contain percent signs.
		if _, err := s.musicSandbox.Resolve(rel, false, sandbox.LiteralPath); err != nil {
			return filepath.SkipDir
		}
		if strings.Contains(strings.ToLower(rel), needle) {
			match := &directoryMatch{item: DirectorySearchItem{Name: name, Path: rel}}
			if sortKey == "date" {
				info, err := entry.Info()
				if err != nil {
					return err
				}
				match.modTime = info.ModTime()
			}
			matches[filepath.ToSlash(rel)] = match
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ordered := make([]*directoryMatch, 0, len(matches))
	for _, match := range matches {
		ordered = append(ordered, match)
	}
	slices.SortFunc(ordered, func(a, b *directoryMatch) int {
		switch sortKey {
		case "date":
			if c := b.modTime.Compare(a.modTime); c != 0 {
				return c
			}
		case "size":
			if c := cmp.Compare(b.size, a.size); c != 0 {
				return c
			}
		}
		return compareDirectoryPaths(a.item, b.item)
	})
	resp := &DirectorySearchResponse{Items: []DirectorySearchItem{}, Total: len(ordered), Limit: limit, Offset: offset}
	if offset >= len(ordered) {
		return resp, nil
	}
	for _, match := range ordered[offset:min(offset+limit, len(ordered))] {
		resp.Items = append(resp.Items, match.item)
	}
	return resp, nil
}
