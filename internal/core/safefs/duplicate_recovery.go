package safefs

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"

	"music-manager/internal/core/sandbox"
)

// Lock order: index/organizer locks first, then this gate. Never acquire an
// index lock while holding it. Lyrics writers take only this gate.
var mediaMutation sync.Mutex

var ErrMediaMutationBusy = errors.New("media mutation in progress; refresh and retry")
var ErrDuplicateRecovery = errors.New("unfinished duplicate merge requires manual recovery")

func LockMediaMutation() func() {
	mediaMutation.Lock()
	return mediaMutation.Unlock
}

func TryMediaMutation() (func(), error) {
	if !mediaMutation.TryLock() {
		return nil, ErrMediaMutationBusy
	}
	return mediaMutation.Unlock, nil
}

// CheckAlbumRecovery is a cheap, fail-closed check before editing an album.
func CheckAlbumRecovery(dir string) error {
	entries, err := ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), sandbox.DuplicateRecoveryPrefix) {
			return fmt.Errorf("%w: %s", ErrDuplicateRecovery, filepath.Join(dir, entry.Name()))
		}
	}
	return nil
}

// FindDuplicateRecovery detects incomplete or damaged stages, including ones
// with missing manifests. Do not follow symlinks or read staged contents.
func FindDuplicateRecovery(root string) ([]string, error) {
	var found []string
	err := WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if sandbox.IsDuplicateRecoveryPath(path) {
			found = append(found, path)
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	return found, err
}

func RejectRecoveryTree(path string) error {
	if sandbox.IsDuplicateRecoveryPath(path) {
		return fmt.Errorf("%w: %s", ErrDuplicateRecovery, path)
	}
	found, err := FindDuplicateRecovery(path)
	if err != nil {
		return err
	}
	if len(found) != 0 {
		return fmt.Errorf("%w: %s", ErrDuplicateRecovery, found[0])
	}
	return nil
}
