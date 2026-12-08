package organizer

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"music-manager/internal/core/safefs"
)

// A snapshot binds the hash to the physical file that was read. A name alone
// is not evidence that a later operation will affect the same object.
type duplicateFileSnapshot struct {
	info os.FileInfo
	hash string
}

type duplicateTrackSnapshot struct {
	audio      *duplicateFileSnapshot
	companions map[string]*duplicateFileSnapshot
}

func snapshotDuplicateFile(path string) (*duplicateFileSnapshot, error) {
	info, err := safefs.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file: %s", path)
	}
	f, err := safefs.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || !sameDuplicateIdentity(info, before) {
		return nil, fmt.Errorf("file changed before hashing: %s", path)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	current, err := safefs.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !sameDuplicateIdentity(before, after) || !sameDuplicateIdentity(after, current) {
		return nil, fmt.Errorf("file changed while hashing: %s", path)
	}
	return &duplicateFileSnapshot{info: after, hash: hex.EncodeToString(h.Sum(nil))}, nil
}

func sameDuplicateIdentity(a, b os.FileInfo) bool {
	return a != nil && b != nil && a.Mode().IsRegular() && b.Mode().IsRegular() &&
		os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func verifyDuplicateFile(path string, expected *duplicateFileSnapshot) error {
	current, err := snapshotDuplicateFile(path)
	if err != nil {
		return err
	}
	if current == nil && expected == nil {
		return nil
	}
	if current == nil || expected == nil || current.hash != expected.hash || !sameDuplicateIdentity(current.info, expected.info) {
		return fmt.Errorf("duplicate file changed: %s", path)
	}
	return nil
}

func duplicateCompanionPath(audio, ext string) string {
	return strings.TrimSuffix(audio, filepath.Ext(audio)) + ext
}

func snapshotDuplicateTrack(audio string) (duplicateTrackSnapshot, error) {
	snapshot := duplicateTrackSnapshot{companions: make(map[string]*duplicateFileSnapshot)}
	var err error
	snapshot.audio, err = snapshotDuplicateFile(audio)
	if err != nil {
		return snapshot, err
	}
	if snapshot.audio == nil {
		return snapshot, fmt.Errorf("duplicate audio missing: %s", audio)
	}
	for _, ext := range companionExtensions {
		snapshot.companions[ext], err = snapshotDuplicateFile(duplicateCompanionPath(audio, ext))
		if err != nil {
			return snapshot, err
		}
	}
	return snapshot, nil
}

// Check the physical directory, not just the index or selected paths. On a
// case-sensitive filesystem A.mp3 and A.MP3 share A.lrc and A.txt.
func duplicateSharedStem(audio string) (bool, error) {
	name := filepath.Base(audio)
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	entries, err := safefs.ReadDir(filepath.Dir(audio))
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		other := entry.Name()
		if other != name && strings.EqualFold(filepath.Ext(other), ".mp3") &&
			strings.EqualFold(strings.TrimSuffix(other, filepath.Ext(other)), stem) {
			return true, nil
		}
	}
	return false, nil
}

func verifyDuplicateTrack(path string, snapshot duplicateTrackSnapshot) error {
	if err := verifyDuplicateFile(path, snapshot.audio); err != nil {
		return err
	}
	for _, ext := range companionExtensions {
		if err := verifyDuplicateFile(duplicateCompanionPath(path, ext), snapshot.companions[ext]); err != nil {
			return err
		}
	}
	return nil
}

// Injectable per transaction: tests can deterministically replace an entry or
// fail an operation without changing process-wide behavior.
type duplicateMergeOps struct {
	rename func(string, string) error
	link   func(string, string) error
	remove func(string) error
}

func defaultDuplicateMergeOps() duplicateMergeOps {
	return duplicateMergeOps{rename: safefs.Rename, link: safefs.Link, remove: safefs.Remove}
}

type stagedDuplicateFile struct {
	original string
	staged   string
	expected *duplicateFileSnapshot
}

func syncDuplicateDirectory(path string) error {
	f, err := safefs.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// Create a private, same-filesystem recovery directory. The scanner ignores
// hidden directories. Original basenames and a manifest make interrupted
// operations recoverable; never recursively delete this directory.
func newDuplicateStage(src, dst string) (string, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(src), ".duplicate-merge-"+hex.EncodeToString(token[:]))
	if err := safefs.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	manifest := filepath.Join(dir, "manifest.json")
	f, err := safefs.OpenFile(manifest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", errors.Join(err, safefs.Remove(dir))
	}
	err = json.NewEncoder(f).Encode(map[string]string{
		"source": filepath.Base(src), "survivor": filepath.Base(dst),
	})
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = syncDuplicateDirectory(dir)
	}
	if err == nil {
		err = syncDuplicateDirectory(filepath.Dir(dir))
	}
	if err != nil {
		return "", errors.Join(err, safefs.Remove(manifest), safefs.Remove(dir))
	}
	return dir, nil
}

// Copy to a private temporary file and publish with an exclusive hard link.
// Unlike Rename, Link cannot overwrite a destination created by another writer.
func publishDuplicateCompanion(stage, src, dst string, expected *duplicateFileSnapshot, ops duplicateMergeOps) error {
	in, err := safefs.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := safefs.CreateTemp(stage, ".publish-*.tmp")
	if err != nil {
		return err
	}
	tmp := out.Name()
	defer safefs.Remove(tmp)
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Chmod(expected.info.Mode().Perm())
	}
	if err == nil {
		err = out.Sync()
	}
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	copySnapshot, err := snapshotDuplicateFile(tmp)
	if err != nil {
		return err
	}
	if copySnapshot == nil || copySnapshot.hash != expected.hash {
		return fmt.Errorf("companion changed during publication: %s", dst)
	}
	if err := verifyDuplicateFile(src, expected); err != nil {
		return err
	}
	return ops.link(tmp, dst)
}

// Restore only to vacant names. Never overwrite a replacement; retain the
// staged original and manifest if a collision or rollback failure occurs.
func restoreDuplicateStage(files []stagedDuplicateFile, ops duplicateMergeOps) error {
	var failures []error
	for i := len(files) - 1; i >= 0; i-- {
		file := files[i]
		if err := ops.link(file.staged, file.original); err != nil {
			failures = append(failures, fmt.Errorf("restore %s: %w", file.original, err))
			continue
		}
		stagedInfo, stagedErr := safefs.Lstat(file.staged)
		originalInfo, originalErr := safefs.Lstat(file.original)
		if stagedErr != nil || originalErr != nil || !os.SameFile(stagedInfo, originalInfo) {
			failures = append(failures, fmt.Errorf("restored name changed: %s", file.original), stagedErr, originalErr)
			continue
		}
		if err := syncDuplicateDirectory(filepath.Dir(file.original)); err != nil {
			failures = append(failures, err)
			continue
		}
		if err := ops.remove(file.staged); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// mergeDuplicatePair stages names by atomic rename before validating the moved
// objects. It keeps staged originals until the survivor and all companions are
// verified. Ordinary operation failures restore source names; new destination
// copies are deliberately not removed during rollback (another writer may have
// claimed them). Crash leftovers or failed restores stay in the recovery dir.
//
// The media service's index lock coordinates its own tracked operations.
// Arbitrary external in-place writes through already-open file descriptors
// cannot be made atomic with pathname operations; external writers must be
// quiesced for a strong no-data-loss guarantee.
func mergeDuplicatePair(src, dst string, source duplicateTrackSnapshot, survivor *duplicateTrackSnapshot, ops duplicateMergeOps) (committed bool, err error) {
	unlock := safefs.LockMediaMutation()
	defer unlock()
	if err := safefs.CheckAlbumRecovery(filepath.Dir(src)); err != nil {
		return false, err
	}
	for _, path := range []string{src, dst} {
		shared, err := duplicateSharedStem(path)
		if err != nil {
			return false, err
		}
		if shared {
			return false, fmt.Errorf("ambiguous companion ownership: %s", path)
		}
	}
	if err := verifyDuplicateTrack(src, source); err != nil {
		return false, err
	}
	if err := verifyDuplicateTrack(dst, *survivor); err != nil {
		return false, err
	}
	if source.audio.hash != survivor.audio.hash {
		return false, errors.New("duplicate audio differs")
	}
	for _, ext := range companionExtensions {
		a, b := source.companions[ext], survivor.companions[ext]
		if a != nil && b != nil && a.hash != b.hash {
			return false, fmt.Errorf("companion conflict: %s", ext)
		}
	}
	stage, err := newDuplicateStage(src, dst)
	if err != nil {
		return false, err
	}
	var files []stagedDuplicateFile
	defer func() {
		var cleanupErr error
		if !committed {
			cleanupErr = restoreDuplicateStage(files, ops)
		} else {
			// Check the entire staged set before removing any backup.
			for _, file := range files {
				cleanupErr = errors.Join(cleanupErr, verifyDuplicateFile(file.staged, file.expected))
			}
			if cleanupErr == nil {
				// Recheck the survivor after reading the staged originals.
				// If it changed, keep all recovery files instead of discarding them.
				cleanupErr = verifyDuplicateTrack(dst, *survivor)
			}
			if cleanupErr == nil {
				for _, file := range files {
					if e := ops.remove(file.staged); e != nil {
						cleanupErr = errors.Join(cleanupErr, e)
						break
					}
				}
			}
		}
		if cleanupErr == nil {
			// Remove the manifest only when all originals have been restored
			// or safely discarded. Unknown entries are never removed.
			entries, e := safefs.ReadDir(stage)
			if e != nil {
				cleanupErr = e
			} else if len(entries) != 1 || entries[0].Name() != "manifest.json" {
				cleanupErr = errors.New("unexpected recovery directory contents")
			} else {
				cleanupErr = ops.remove(filepath.Join(stage, "manifest.json"))
				if cleanupErr == nil {
					cleanupErr = ops.remove(stage)
				}
			}
		}
		if cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("manual duplicate recovery required in %s: %w", stage, cleanupErr))
		}
	}()

	stageFile := func(path string, expected *duplicateFileSnapshot) error {
		if expected == nil {
			return verifyDuplicateFile(path, nil)
		}
		staged := filepath.Join(stage, filepath.Base(path))
		if err := ops.rename(path, staged); err != nil {
			return err
		}
		// Record before verification: if a concurrent replacement was moved,
		// restore that replacement instead of deleting it.
		files = append(files, stagedDuplicateFile{original: path, staged: staged, expected: expected})
		if err := syncDuplicateDirectory(stage); err != nil {
			return err
		}
		if err := syncDuplicateDirectory(filepath.Dir(path)); err != nil {
			return err
		}
		return verifyDuplicateFile(staged, expected)
	}
	if err := stageFile(src, source.audio); err != nil {
		return false, err
	}
	for _, ext := range companionExtensions {
		if err := stageFile(duplicateCompanionPath(src, ext), source.companions[ext]); err != nil {
			return false, err
		}
	}
	next := duplicateTrackSnapshot{audio: survivor.audio, companions: make(map[string]*duplicateFileSnapshot)}
	for _, ext := range companionExtensions {
		next.companions[ext] = survivor.companions[ext]
		a := source.companions[ext]
		if a == nil || survivor.companions[ext] != nil {
			continue
		}
		dest := duplicateCompanionPath(dst, ext)
		staged := filepath.Join(stage, filepath.Base(duplicateCompanionPath(src, ext)))
		if err := publishDuplicateCompanion(stage, staged, dest, a, ops); err != nil {
			return false, err
		}
		snapshot, err := snapshotDuplicateFile(dest)
		if err != nil {
			return false, err
		}
		if snapshot == nil || snapshot.hash != a.hash {
			return false, fmt.Errorf("published companion changed: %s", dest)
		}
		next.companions[ext] = snapshot
	}
	for _, path := range []string{src, dst} {
		shared, err := duplicateSharedStem(path)
		if err != nil {
			return false, err
		}
		if shared {
			return false, fmt.Errorf("ambiguous companion ownership: %s", path)
		}
	}
	if err := verifyDuplicateFile(src, nil); err != nil {
		return false, err
	}
	for _, ext := range companionExtensions {
		if err := verifyDuplicateFile(duplicateCompanionPath(src, ext), nil); err != nil {
			return false, err
		}
	}
	if err := verifyDuplicateTrack(dst, next); err != nil {
		return false, err
	}
	if err := syncDuplicateDirectory(filepath.Dir(dst)); err != nil {
		return false, err
	}
	for _, file := range files {
		if err := verifyDuplicateFile(file.staged, file.expected); err != nil {
			return false, err
		}
	}
	*survivor = next
	return true, nil
}
