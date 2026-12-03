package filemanager

import (
	"container/heap"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

// DirectorySearchItem names one physical directory below MUSIC_DIR.
type DirectorySearchItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirectorySearchResponse is a stable page of matching physical directories.
type DirectorySearchResponse struct {
	Items  []DirectorySearchItem `json:"items"`
	Total  int                   `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

type directoryMaxHeap []DirectorySearchItem

func (h directoryMaxHeap) Len() int { return len(h) }
func (h directoryMaxHeap) Less(i, j int) bool {
	return compareDirectoryPaths(h[i], h[j]) > 0
}
func (h directoryMaxHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *directoryMaxHeap) Push(x any)   { *h = append(*h, x.(DirectorySearchItem)) }
func (h *directoryMaxHeap) Pop() any {
	last := len(*h) - 1
	item := (*h)[last]
	*h = (*h)[:last]
	return item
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
	keep := offset + limit
	matches := make(directoryMaxHeap, 0, min(keep, 1000))
	total := 0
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
			total++
			item := DirectorySearchItem{Name: name, Path: rel}
			if len(matches) < keep {
				heap.Push(&matches, item)
			} else if compareDirectoryPaths(item, matches[0]) < 0 {
				matches[0] = item
				heap.Fix(&matches, 0)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(matches, compareDirectoryPaths)
	resp := &DirectorySearchResponse{Items: []DirectorySearchItem{}, Total: total, Limit: limit, Offset: offset}
	if offset >= total {
		return resp, nil
	}
	resp.Items = matches[offset:]
	return resp, nil
}
