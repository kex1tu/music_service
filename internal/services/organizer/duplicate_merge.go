package organizer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"music-manager/internal/core/sandbox"
)

// MergeDuplicateGroup keeps the first track. A group with differing audio or
// sidecars is left intact. Returned paths identify the audio files actually removed.
func MergeDuplicateGroup(sb *sandbox.PathSandbox, paths []string) (removed []string, err error) {
	return MergeIndexedDuplicateGroup(context.Background(), nil, sb, paths)
}

// MergeIndexedDuplicateGroup journals each merged track and retains the survivor's index ID.
func MergeIndexedDuplicateGroup(ctx context.Context, index TrackChanger, sb *sandbox.PathSandbox, paths []string) (removed []string, err error) {
	if len(paths) < 2 {
		return nil, nil
	}
	if sb == nil {
		return nil, errors.New("music sandbox not initialized")
	}

	dir := filepath.Dir(paths[0])
	album, err := sb.Resolve(dir, true, sandbox.LiteralPath)
	if err != nil {
		return nil, err
	}
	lock := getAlbumLock(album)
	lock.Lock()
	defer lock.Unlock()

	fullPaths := make([]string, 0, len(paths))
	seen := make(map[string]bool)
	snapshots := make([]duplicateTrackSnapshot, 0, len(paths))
	companionHashes := make(map[string]string)
	var audioHash string
	for i, rel := range paths {
		// Indexed paths contain literal filesystem names, including percent signs.
		full, err := sb.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			return nil, err
		}
		roundTrip, err := sb.ToRelative(full)
		if err != nil || roundTrip != rel || filepath.Dir(full) != album || seen[full] || !strings.EqualFold(filepath.Ext(full), ".mp3") {
			return nil, fmt.Errorf("invalid duplicate group path: %s", rel)
		}
		seen[full] = true
		fullPaths = append(fullPaths, full)

		// A sidecar may belong to another (even unindexed) physical MP3.
		// Ambiguous stems are deliberately left for manual resolution.
		shared, err := duplicateSharedStem(full)
		if err != nil {
			return nil, err
		}
		if shared {
			return nil, nil
		}
		snapshot, err := snapshotDuplicateTrack(full)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snapshot)
		if i == 0 {
			audioHash = snapshot.audio.hash
		} else if snapshot.audio.hash != audioHash {
			return nil, nil
		}
		for ext, file := range snapshot.companions {
			if file == nil {
				continue
			}
			if previous, ok := companionHashes[ext]; ok && previous != file.hash {
				return nil, nil
			}
			companionHashes[ext] = file.hash
		}
	}

	for i, full := range fullPaths[1:] {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		err := ApplyTrackChange(ctx, index, full, fullPaths[0], true, func() error {
			committed, err := mergeDuplicatePair(full, fullPaths[0], snapshots[i+1], &snapshots[0], defaultDuplicateMergeOps())
			if committed {
				removed = append(removed, paths[i+1])
			}
			return err
		})
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}
