package audit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/services/organizer"
)

// deleteExplicitDuplicate is a confirmed deletion, not a merge. Content
// differences and shared lyric stems are reported but do not veto the choice.
// Only the exact selected MP3 and its same-stem .lrc/.txt are removed.
func (s *Service) deleteExplicitDuplicate(ctx context.Context, keepPath, path string) (removed bool, warnings []string, err error) {
	if s.musicSandbox == nil {
		return false, nil, errors.New("music sandbox not initialized")
	}
	resolve := func(rel string) (string, error) {
		full, err := s.musicSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			return "", err
		}
		actual, err := s.musicSandbox.ToRelative(full)
		if err != nil || actual != rel || !strings.EqualFold(filepath.Ext(full), ".mp3") {
			return "", fmt.Errorf("invalid duplicate path: %s", rel)
		}
		return full, nil
	}
	keep, err := resolve(keepPath)
	if err != nil {
		return false, nil, err
	}
	target, err := resolve(path)
	if err != nil {
		return false, nil, err
	}
	if keep == target || filepath.Dir(keep) != filepath.Dir(target) {
		return false, nil, errors.New("invalid duplicate selection")
	}
	index := s.deletionIndex
	if index == nil {
		index, _ = s.scanner.(LibraryDeletionIndex)
	}
	if index == nil {
		return false, nil, errors.New("library deletion index not initialized")
	}

	var sharedTracks []string
	_, err = index.DeletePath(ctx, target, false, func() error {
		unlock := safefs.LockMediaMutation()
		defer unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := safefs.CheckAlbumRecovery(filepath.Dir(target)); err != nil {
			return err
		}
		regular := func(full string) (os.FileInfo, error) {
			info, err := safefs.Lstat(full)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("not a regular file: %s", full)
			}
			return info, nil
		}
		keepInfo, err := regular(keep)
		if err != nil {
			return fmt.Errorf("surviving file unavailable: %w", err)
		}
		targetInfo, err := regular(target)
		if err != nil {
			return err
		}
		sameContents := func(a, b string) (bool, error) {
			ah, err := organizer.FileSHA256(a)
			if err != nil {
				return false, err
			}
			bh, err := organizer.FileSHA256(b)
			return ah == bh, err
		}
		equal, err := sameContents(keep, target)
		if err != nil {
			return err
		}
		if !equal {
			warnings = append(warnings, path+": содержимое MP3 отличается (SHA-256)")
		}
		stem := strings.TrimSuffix(target, filepath.Ext(target))
		keepStem := strings.TrimSuffix(keep, filepath.Ext(keep))
		type lyric struct {
			path string
			info os.FileInfo
		}
		var lyrics []lyric
		for _, ext := range []string{".lrc", ".txt"} {
			full := stem + ext
			info, err := regular(full)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			lyrics = append(lyrics, lyric{full, info})
			other := keepStem + ext
			if other == full {
				continue
			}
			_, err = regular(other)
			if errors.Is(err, os.ErrNotExist) {
				warnings = append(warnings, path+": уникальный "+ext+" будет удалён")
				continue
			}
			if err != nil {
				return err
			}
			equal, err := sameContents(full, other)
			if err != nil {
				return err
			}
			if !equal {
				warnings = append(warnings, path+": содержимое "+ext+" отличается")
			}
		}
		if len(lyrics) > 0 {
			entries, err := safefs.ReadDir(filepath.Dir(target))
			if err != nil {
				return err
			}
			for _, entry := range entries {
				name := entry.Name()
				if name == filepath.Base(target) || !strings.EqualFold(filepath.Ext(name), ".mp3") {
					continue
				}
				otherStem := strings.TrimSuffix(name, filepath.Ext(name))
				if strings.EqualFold(otherStem, filepath.Base(stem)) {
					warnings = append(warnings, path+": неоднозначная принадлежность текста к "+name)
					if otherStem == filepath.Base(stem) && entry.Type().IsRegular() {
						sharedTracks = append(sharedTracks, filepath.Join(filepath.Dir(target), name))
					}
				}
			}
		}
		// Recheck names before removing anything; never follow a replaced link.
		verify := func(full string, before os.FileInfo) error {
			current, err := regular(full)
			if err != nil {
				return err
			}
			if !os.SameFile(before, current) || before.Size() != current.Size() || !before.ModTime().Equal(current.ModTime()) {
				return fmt.Errorf("file changed before deletion: %s", full)
			}
			return nil
		}
		if err := verify(keep, keepInfo); err != nil {
			return err
		}
		if err := verify(target, targetInfo); err != nil {
			return err
		}
		for _, text := range lyrics {
			if err := verify(text.path, text.info); err != nil {
				return err
			}
		}
		for _, text := range lyrics {
			if err := safefs.Remove(text.path); err != nil {
				return fmt.Errorf("remove lyric %s: %w", text.path, err)
			}
		}
		if err := safefs.Remove(target); err != nil {
			return err
		}
		removed = true
		return nil
	})
	// A shared same-stem lyric may have served a surviving MP3 too. Reindex
	// those files outside the deletion index's lock, even after a partial error.
	if s.scanner != nil {
		for _, full := range sharedTracks {
			rel, relErr := s.musicSandbox.ToRelative(full)
			if relErr != nil {
				err = errors.Join(err, relErr)
				continue
			}
			err = errors.Join(err, s.scanner.IndexFile(full, rel))
		}
	}
	return removed, warnings, err
}
