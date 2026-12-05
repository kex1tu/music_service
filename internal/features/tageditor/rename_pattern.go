package tageditor

import (
	"context"
	"errors"
	"fmt"
	"music-manager/internal/services/organizer"
	"os"
	"path/filepath"
	"strings"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

// RenamePattern выполняет пакетное безопасное переименование файлов по шаблону с проверкой песочницы.
func (s *Service) RenamePattern(ctx context.Context, req RenamePatternRequest) ([]RenamePatternResult, error) {
	if s.musicSandbox == nil {
		return nil, ErrSandboxViolation
	}

	results := make([]RenamePatternResult, 0, len(req.Items))
	claimedTargets := make(map[string]bool)

	for _, item := range req.Items {
		itemCurrent := item.CurrentPath
		itemNew := item.NewName

		if strings.TrimSpace(itemCurrent) == "" || strings.TrimSpace(itemNew) == "" {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     "",
				Status:      "error",
				Error:       "current_path and new_name cannot be empty",
			})
			continue
		}
		if err := s.validateLiteralPath(itemCurrent); err != nil {
			results = append(results, RenamePatternResult{CurrentPath: item.CurrentPath, Status: "error", Error: err.Error()})
			continue
		}
		if err := s.validateLiteralPath(filepath.Join(filepath.Dir(itemCurrent), itemNew)); err != nil {
			results = append(results, RenamePatternResult{CurrentPath: item.CurrentPath, Status: "error", Error: err.Error()})
			continue
		}

		targetProposedRel := filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(itemCurrent), itemNew)))

		// 1. Разрешаем текущий путь внутри песочницы
		currentFull, err := s.musicSandbox.Resolve(itemCurrent, true, sandbox.LiteralPath)
		if err != nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetProposedRel,
				Status:      "error",
				Error:       err.Error(),
			})
			continue
		}

		// Проверяем существование исходного файла
		stCurrent, err := safefs.Stat(currentFull)
		if err != nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetProposedRel,
				Status:      "error",
				Error:       "source file does not exist",
			})
			continue
		}
		if stCurrent.IsDir() {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetProposedRel,
				Status:      "error",
				Error:       "source path is a directory",
			})
			continue
		}

		// 2. Валидируем и разрешаем целевой путь внутри песочницы
		targetFull, err := s.musicSandbox.Resolve(filepath.Join(filepath.Dir(itemCurrent), itemNew), true, sandbox.LiteralPath)
		if err != nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetProposedRel,
				Status:      "error",
				Error:       err.Error(),
			})
			continue
		}

		targetRel, err := s.musicSandbox.ToRelative(targetFull)
		if err != nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetProposedRel,
				Status:      "error",
				Error:       err.Error(),
			})
			continue
		}

		// 3. Если путь не изменился
		if currentFull == targetFull {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetRel,
				Status:      "ok",
			})
			continue
		}

		// 4. Проверка коллизий
		if _, err := safefs.Stat(targetFull); err == nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetRel,
				Status:      "conflict",
				Error:       "target file already exists",
			})
			continue
		}

		if claimedTargets[targetFull] {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetRel,
				Status:      "conflict",
				Error:       "target file collision within batch",
			})
			continue
		}
		// Both companion paths are client-derived filesystem names. Resolve
		// each before stat or rename, including a destination that does not yet exist.
		companions := make([]struct{ source, target string }, 0, 2)
		currentBase := strings.TrimSuffix(itemCurrent, filepath.Ext(itemCurrent))
		targetBase := strings.TrimSuffix(targetRel, filepath.Ext(targetRel))
		var companionErr error
		for _, ext := range []string{".lrc", ".txt"} {
			source, err := s.musicSandbox.Resolve(currentBase+ext, false, sandbox.LiteralPath)
			if err != nil {
				companionErr = err
				break
			}
			target, err := s.musicSandbox.Resolve(targetBase+ext, false, sandbox.LiteralPath)
			if err != nil {
				companionErr = err
				break
			}
			if info, err := safefs.Lstat(source); err == nil {
				if !info.Mode().IsRegular() {
					companionErr = fmt.Errorf("companion is not a regular file")
					break
				}
				if _, err := safefs.Lstat(target); err == nil {
					companionErr = fmt.Errorf("target companion file already exists")
					break
				} else if !errors.Is(err, os.ErrNotExist) {
					companionErr = err
					break
				}
				companions = append(companions, struct{ source, target string }{source, target})
			} else if !errors.Is(err, os.ErrNotExist) {
				companionErr = err
				break
			}
		}
		if companionErr != nil {
			results = append(results, RenamePatternResult{CurrentPath: item.CurrentPath, NewPath: targetRel, Status: "error", Error: companionErr.Error()})
			continue
		}
		claimedTargets[targetFull] = true

		// 5. В режиме dry_run возвращаем статус "ok" без изменения файловой системы
		if req.DryRun {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetRel,
				Status:      "ok",
			})
			continue
		}

		// 6. Убеждаемся, что целевая директория существует
		targetDir := filepath.Dir(targetFull)
		if err := safefs.MkdirAll(targetDir, 0755); err != nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetRel,
				Status:      "error",
				Error:       "failed to create destination directory: " + err.Error(),
			})
			continue
		}

		rename := func() error {
			if currentFull != targetFull {
				if _, err := safefs.Lstat(targetFull); err == nil {
					return fmt.Errorf("target file already exists")
				} else if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			if err := moveNoReplace(currentFull, targetFull); err != nil {
				return fmt.Errorf("failed to rename file: %w", err)
			}
			// Move the already validated companions with the audio file.
			moved := make([]struct{ source, target string }, 0, len(companions))
			for _, companion := range companions {
				if err := moveNoReplace(companion.source, companion.target); err != nil {
					for i := len(moved) - 1; i >= 0; i-- {
						err = errors.Join(err, moveNoReplace(moved[i].target, moved[i].source))
					}
					return fmt.Errorf("failed to rename companion (audio rollback attempted): %w", errors.Join(err, moveNoReplace(targetFull, currentFull)))
				}
				moved = append(moved, companion)
			}

			return nil
		}
		err = organizer.ApplyTrackChange(ctx, s.trackIndex, currentFull, targetFull, false, rename)
		if err == nil && s.trackIndex == nil && s.repo != nil {
			currentRel, _ := s.musicSandbox.ToRelative(currentFull)
			err = s.repo.UpdateTrackFilePath(ctx, currentRel, targetRel)
		}
		if err != nil {
			results = append(results, RenamePatternResult{
				CurrentPath: item.CurrentPath,
				NewPath:     targetRel,
				Status:      "error",
				Error:       err.Error(),
			})
			continue
		}

		results = append(results, RenamePatternResult{
			CurrentPath: item.CurrentPath,
			NewPath:     targetRel,
			Status:      "ok",
		})
	}

	return results, nil
}

// moveNoReplace publishes the destination atomically without replacing a file
// created after preflight, then removes the original name. Both paths have
// already passed PathSandbox.Resolve.
func moveNoReplace(source, target string) error {
	if err := safefs.Link(source, target); err != nil {
		return err
	}
	if err := safefs.Remove(source); err != nil {
		// Keep the new hard link when removal fails: deleting it could lose the
		// only surviving name if another actor removed source concurrently.
		return fmt.Errorf("source removal failed; linked destination retained: %w", err)
	}
	return nil
}
