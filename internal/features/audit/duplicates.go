package audit

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
)

func (s *Service) GetDuplicates(ctx context.Context) (*DuplicatesResponse, error) {
	candidates, err := s.repo.GetTracksForDuplicatesScan(ctx)
	if err != nil {
		return nil, err
	}

	groupsMap := make(map[string][]TrackCandidateDTO)
	for _, tr := range candidates {
		albumDir := filepath.Dir(tr.FilePath)
		cleanTit := strings.ToLower(strings.TrimSpace(id3.CleanTitle(tr.Title, "")))
		key := fmt.Sprintf("%s::%s", albumDir, cleanTit)
		groupsMap[key] = append(groupsMap[key], tr)
	}

	var groups []DuplicateGroup
	totalDupes := 0

	for key, trList := range groupsMap {
		if len(trList) < 2 {
			continue
		}
		first := trList[0]
		albumDir := filepath.Dir(first.FilePath)

		var tracks []DuplicateFile
		for _, t := range trList {
			sz := t.SizeBytes
			d := t.Duration
			br := t.Bitrate
			tracks = append(tracks, DuplicateFile{
				Path:       t.FilePath,
				Filename:   filepath.Base(t.FilePath),
				SizeBytes:  &sz,
				Duration:   &d,
				Bitrate:    &br,
				ModifiedAt: time.Now().UTC().Format(time.RFC3339),
			})
		}
		totalDupes += len(tracks) - 1
		groups = append(groups, DuplicateGroup{
			Key:      key,
			Title:    first.Title,
			Artist:   first.Artist,
			AlbumDir: albumDir,
			Album:    first.Album,
			Tracks:   tracks,
		})
	}

	// Deterministic sort of duplicate groups
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Key < groups[j].Key
	})

	return &DuplicatesResponse{
		Groups:              groups,
		TotalDuplicateFiles: totalDupes,
	}, nil
}

var duplicateMutationMu sync.Mutex

func (s *Service) FixDuplicates(ctx context.Context, pathsToDelete []string) (*FixDuplicatesResponse, error) {
	return s.FixSelectedDuplicates(ctx, "", pathsToDelete)
}

// FixSelectedDuplicates validates the current indexed groups before touching files.
// Each selected group must retain at least one track; the organizer then checks
// audio and sidecar hashes before removing any selected copy.
func (s *Service) FixSelectedDuplicates(ctx context.Context, groupKey string, pathsToDelete []string) (*FixDuplicatesResponse, error) {
	if len(pathsToDelete) == 0 {
		return rejectedDuplicateSelection("paths_to_delete must not be empty"), nil
	}
	duplicateMutationMu.Lock()
	defer duplicateMutationMu.Unlock()

	report, err := s.GetDuplicates(ctx)
	if err != nil {
		return nil, err
	}
	byPath := make(map[string]DuplicateGroup)
	groupFound := groupKey == ""
	for _, group := range report.Groups {
		if group.Key == groupKey {
			groupFound = true
		}
		for _, track := range group.Tracks {
			byPath[track.Path] = group
		}
	}
	if !groupFound {
		return rejectedDuplicateSelection("duplicate group no longer exists"), nil
	}
	selected := make(map[string]bool, len(pathsToDelete))
	for _, path := range pathsToDelete {
		group, ok := byPath[path]
		if !ok || (groupKey != "" && group.Key != groupKey) || selected[path] {
			return rejectedDuplicateSelection("selected path is not a unique member of the current duplicate group"), nil
		}
		selected[path] = true
	}
	type mergePlan struct {
		groupKey, keepPath string
		selected           []string
	}
	var plans []mergePlan
	for _, group := range report.Groups {
		var survivors []DuplicateFile
		var selectedPaths []string
		for _, track := range group.Tracks {
			if selected[track.Path] {
				selectedPaths = append(selectedPaths, track.Path)
			} else {
				survivors = append(survivors, track)
			}
		}
		if len(selectedPaths) == 0 {
			continue
		}
		if len(survivors) == 0 {
			return rejectedDuplicateSelection("duplicate group has no surviving file"), nil
		}
		keep := survivors[s.selectCanonicalTrack(survivors)].Path
		plans = append(plans, mergePlan{groupKey: group.Key, keepPath: keep, selected: selectedPaths})
	}
	result := &FixDuplicatesResponse{}
	for _, plan := range plans {
		if err := ctx.Err(); err != nil {
			result.Errors = append(result.Errors, err.Error())
			break
		}
		s.mergeDuplicateSelection(ctx, result, plan.groupKey, plan.keepPath, plan.selected)
	}
	result.DeletedCount = len(result.DeletedFiles)
	result.Success = len(result.Errors) == 0
	return result, nil
}

func rejectedDuplicateSelection(reason string) *FixDuplicatesResponse {
	return &FixDuplicatesResponse{Success: false, Errors: []string{reason}}
}

func (s *Service) mergeDuplicateSelection(ctx context.Context, result *FixDuplicatesResponse, groupKey, keepPath string, selected []string) {
	paths := append([]string{keepPath}, selected...)
	removed, err := organizer.MergeIndexedDuplicateGroup(ctx, s.trackIndex, s.musicSandbox, paths)
	if err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", groupKey, err))
	}
	if len(removed) < len(selected) {
		result.ReviewGroups++
	}
	for _, path := range removed {
		result.DeletedFiles = append(result.DeletedFiles, path)
		if s.trackIndex == nil {
			if err := s.repo.DeleteTrackAndCleanup(ctx, path); err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, err))
			}
		}
	}
}

func (s *Service) FixAllDuplicates(ctx context.Context) (*FixDuplicatesResponse, error) {
	return s.fixDuplicateGroups(ctx, "")
}

func (s *Service) FixDuplicateGroup(ctx context.Context, groupKey string) (*FixDuplicatesResponse, error) {
	if groupKey == "" {
		return &FixDuplicatesResponse{Success: true}, nil
	}
	return s.fixDuplicateGroups(ctx, groupKey)
}

func (s *Service) fixDuplicateGroups(ctx context.Context, groupKey string) (*FixDuplicatesResponse, error) {
	duplicateMutationMu.Lock()
	defer duplicateMutationMu.Unlock()

	report, err := s.GetDuplicates(ctx)
	if err != nil {
		return nil, err
	}
	if groupKey != "" {
		found := false
		for _, grp := range report.Groups {
			if grp.Key == groupKey {
				found = true
				break
			}
		}
		if !found {
			return rejectedDuplicateSelection("duplicate group no longer exists"), nil
		}
	}

	result := &FixDuplicatesResponse{}
	for _, grp := range report.Groups {
		if err := ctx.Err(); err != nil {
			result.Errors = append(result.Errors, err.Error())
			break
		}
		if groupKey != "" && grp.Key != groupKey {
			continue
		}

		keep := s.selectCanonicalTrack(grp.Tracks)
		paths := []string{grp.Tracks[keep].Path}
		for i, track := range grp.Tracks {
			if i != keep {
				paths = append(paths, track.Path)
			}
		}

		removed, err := organizer.MergeIndexedDuplicateGroup(ctx, s.trackIndex, s.musicSandbox, paths)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", grp.Key, err))
		}
		if len(removed) < len(paths)-1 {
			result.ReviewGroups++
		}
		for _, path := range removed {
			result.DeletedFiles = append(result.DeletedFiles, path)
			if s.trackIndex == nil {
				if err := s.repo.DeleteTrackAndCleanup(ctx, path); err != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, err))
				}
			}
		}
	}

	result.DeletedCount = len(result.DeletedFiles)
	result.Success = len(result.Errors) == 0
	return result, nil
}

func (s *Service) ResolveDuplicates(ctx context.Context, groupKey, keepPath string, pathsToDelete []string) (*FixDuplicatesResponse, error) {
	duplicateMutationMu.Lock()
	defer duplicateMutationMu.Unlock()
	if groupKey == "" || keepPath == "" || len(pathsToDelete) == 0 {
		return rejectedDuplicateSelection("group, surviving file, and files to remove are required"), nil
	}
	report, err := s.GetDuplicates(ctx)
	if err != nil {
		return nil, err
	}
	for _, group := range report.Groups {
		if group.Key != groupKey {
			continue
		}
		members := make(map[string]bool, len(group.Tracks))
		for _, track := range group.Tracks {
			members[track.Path] = true
		}
		if !members[keepPath] {
			return rejectedDuplicateSelection("surviving file is not in the current duplicate group"), nil
		}
		selected := make(map[string]bool, len(pathsToDelete))
		for _, path := range pathsToDelete {
			if path == keepPath || !members[path] || selected[path] {
				return rejectedDuplicateSelection("selected path is not a unique removable member of the current duplicate group"), nil
			}
			selected[path] = true
		}
		result := &FixDuplicatesResponse{}
		for _, path := range pathsToDelete {
			removed, warnings, err := s.deleteExplicitDuplicate(ctx, keepPath, path)
			result.Warnings = append(result.Warnings, warnings...)
			if removed {
				result.DeletedFiles = append(result.DeletedFiles, path)
			}
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, err))
			}
		}
		result.DeletedCount = len(result.DeletedFiles)
		result.Success = len(result.Errors) == 0 && result.DeletedCount == len(pathsToDelete)
		if !result.Success {
			result.ReviewGroups = 1
		}
		s.InvalidateSummary()
		return result, nil
	}
	return rejectedDuplicateSelection("duplicate group no longer exists"), nil
}

func (s *Service) selectCanonicalTrack(tracks []DuplicateFile) int {
	indices := make([]int, len(tracks))
	for i := range indices {
		indices[i] = i
	}

	sort.SliceStable(indices, func(i, j int) bool {
		a := tracks[indices[i]]
		b := tracks[indices[j]]
		aName := strings.ToLower(a.Filename)
		bName := strings.ToLower(b.Filename)

		aIsDup := strings.Contains(aName, " (1)") || strings.Contains(aName, " (2)") ||
			strings.Contains(aName, "_dup") || strings.Contains(aName, " copy") || strings.Contains(aName, " - копия")
		bIsDup := strings.Contains(bName, " (1)") || strings.Contains(bName, " (2)") ||
			strings.Contains(bName, "_dup") || strings.Contains(bName, " copy") || strings.Contains(bName, " - копия")

		if aIsDup != bIsDup {
			return !aIsDup
		}

		aBr := 0
		if a.Bitrate != nil {
			aBr = *a.Bitrate
		}
		bBr := 0
		if b.Bitrate != nil {
			bBr = *b.Bitrate
		}
		if aBr != bBr {
			return aBr > bBr
		}

		var aSz, bSz int64
		if a.SizeBytes != nil {
			aSz = *a.SizeBytes
		}
		if b.SizeBytes != nil {
			bSz = *b.SizeBytes
		}
		if aSz != bSz {
			return aSz > bSz
		}

		return len(aName) < len(bName)
	})

	return indices[0]
}
