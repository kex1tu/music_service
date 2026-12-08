package organizer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

func duplicateFixture(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "A.mp3"), filepath.Join(dir, "B.mp3")
	for path, content := range map[string]string{src: "identical audio", dst: "identical audio", filepath.Join(dir, "A.lrc"): "unique lyrics", filepath.Join(dir, "A.txt"): "plain lyrics"} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, src, dst
}

func requireDuplicateContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s: got %q, err=%v, want %q", path, data, err, want)
	}
}

func duplicateTestSnapshots(t *testing.T, src, dst string) (duplicateTrackSnapshot, duplicateTrackSnapshot) {
	t.Helper()
	source, err := snapshotDuplicateTrack(src)
	if err != nil {
		t.Fatal(err)
	}
	dest, err := snapshotDuplicateTrack(dst)
	if err != nil {
		t.Fatal(err)
	}
	return source, dest
}

func TestDuplicateMergeSharedCompanionWithUnselectedMP3(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	other := filepath.Join(dir, "A.MP3")
	if err := os.WriteFile(other, []byte("different recording"), 0644); err != nil {
		t.Fatal(err)
	}
	sb, err := sandbox.NewPathSandbox(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	removed, err := MergeDuplicateGroup(sb, []string{filepath.Base(dst), filepath.Base(src)})
	if err != nil || len(removed) != 0 {
		t.Fatalf("ambiguous group mutated: %v, %v", removed, err)
	}
	requireDuplicateContent(t, src, "identical audio")
	requireDuplicateContent(t, other, "different recording")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
}

func TestDuplicateMergeRejectsConflictingTXT(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "B.txt"), []byte("other text"), 0644); err != nil {
		t.Fatal(err)
	}
	sb, err := sandbox.NewPathSandbox(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	removed, err := MergeDuplicateGroup(sb, []string{filepath.Base(dst), filepath.Base(src)})
	if err != nil || len(removed) != 0 {
		t.Fatalf("conflicting group mutated: %v, %v", removed, err)
	}
	requireDuplicateContent(t, src, "identical audio")
	requireDuplicateContent(t, filepath.Join(dir, "A.txt"), "plain lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "B.txt"), "other text")
}

func TestDuplicateMergeReplacementAfterHashIsNotDeleted(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	ops := defaultDuplicateMergeOps()
	ops.rename = func(from, to string) error {
		if from == src {
			if err := os.Rename(src, src+".external-backup"); err != nil {
				return err
			}
			if err := os.WriteFile(src, []byte("replacement recording"), 0644); err != nil {
				return err
			}
		}
		return safefs.Rename(from, to)
	}
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, ops)
	if committed || err == nil {
		t.Fatalf("replacement accepted: %t, %v", committed, err)
	}
	requireDuplicateContent(t, src, "replacement recording")
	requireDuplicateContent(t, src+".external-backup", "identical audio")
	requireDuplicateContent(t, dst, "identical audio")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
}

func TestDuplicateMergeNeverOverwritesNewCompanion(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	destLRC := filepath.Join(dir, "B.lrc")
	ops := defaultDuplicateMergeOps()
	ops.link = func(from, to string) error {
		if to == destLRC {
			if err := os.WriteFile(destLRC, []byte("concurrent unique lyrics"), 0644); err != nil {
				return err
			}
		}
		return safefs.Link(from, to)
	}
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, ops)
	if committed || err == nil {
		t.Fatalf("destination collision accepted: %t, %v", committed, err)
	}
	requireDuplicateContent(t, destLRC, "concurrent unique lyrics")
	requireDuplicateContent(t, src, "identical audio")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "A.txt"), "plain lyrics")
}

func TestDuplicateMergeRollsBackPartialStage(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	ops := defaultDuplicateMergeOps()
	ops.rename = func(from, to string) error {
		if from == filepath.Join(dir, "A.txt") {
			return errors.New("injected TXT failure")
		}
		return safefs.Rename(from, to)
	}
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, ops)
	if committed || err == nil {
		t.Fatalf("partial stage accepted: %t, %v", committed, err)
	}
	requireDuplicateContent(t, src, "identical audio")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "A.txt"), "plain lyrics")
	dirs, err := filepath.Glob(filepath.Join(dir, ".duplicate-merge-*"))
	if err != nil || len(dirs) != 0 {
		t.Fatalf("unexpected recovery leftovers: %v, %v", dirs, err)
	}
}

func TestDuplicateMergePreservesStageWhenRollbackCollides(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	ops := defaultDuplicateMergeOps()
	ops.rename = func(from, to string) error {
		if from == filepath.Join(dir, "A.txt") {
			if err := os.WriteFile(src, []byte("new recording"), 0644); err != nil {
				return err
			}
			return errors.New("injected failure with replaced source")
		}
		return safefs.Rename(from, to)
	}
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, ops)
	if committed || err == nil || !strings.Contains(err.Error(), "manual duplicate recovery required") {
		t.Fatalf("expected preserved recovery stage: %t, %v", committed, err)
	}
	requireDuplicateContent(t, src, "new recording")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
	dirs, err := filepath.Glob(filepath.Join(dir, ".duplicate-merge-*"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("expected one recovery directory: %v, %v", dirs, err)
	}
	requireDuplicateContent(t, filepath.Join(dirs[0], "A.mp3"), "identical audio")
	if _, err := os.Stat(filepath.Join(dirs[0], "manifest.json")); err != nil {
		t.Fatal(err)
	}
}

func TestDuplicateMergePreservesUniqueCompanionsOnSuccess(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, defaultDuplicateMergeOps())
	if !committed || err != nil {
		t.Fatalf("merge failed: %t, %v", committed, err)
	}
	requireDuplicateContent(t, dst, "identical audio")
	requireDuplicateContent(t, filepath.Join(dir, "B.lrc"), "unique lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "B.txt"), "plain lyrics")
	for _, path := range []string{src, filepath.Join(dir, "A.lrc"), filepath.Join(dir, "A.txt")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("source still present: %s, %v", path, err)
		}
	}
	dirs, err := filepath.Glob(filepath.Join(dir, ".duplicate-merge-*"))
	if err != nil || len(dirs) != 0 {
		t.Fatalf("unexpected recovery leftovers: %v, %v", dirs, err)
	}
}

func TestDuplicateMergeRollsBackWhenSurvivorChangesAfterStaging(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	ops := defaultDuplicateMergeOps()
	ops.rename = func(from, to string) error {
		if from == filepath.Join(dir, "A.txt") {
			if err := os.WriteFile(dst, []byte("changed survivor"), 0644); err != nil {
				return err
			}
		}
		return safefs.Rename(from, to)
	}
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, ops)
	if committed || err == nil {
		t.Fatalf("changed survivor accepted: %t, %v", committed, err)
	}
	requireDuplicateContent(t, src, "identical audio")
	requireDuplicateContent(t, dst, "changed survivor")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "A.txt"), "plain lyrics")
}

func TestDuplicateMergeRollsBackAfterPartialPublication(t *testing.T) {
	dir, src, dst := duplicateFixture(t)
	source, survivor := duplicateTestSnapshots(t, src, dst)
	ops := defaultDuplicateMergeOps()
	ops.link = func(from, to string) error {
		if to == filepath.Join(dir, "B.txt") {
			return errors.New("injected second publication failure")
		}
		return safefs.Link(from, to)
	}
	committed, err := mergeDuplicatePair(src, dst, source, &survivor, ops)
	if committed || err == nil {
		t.Fatalf("partial publication accepted: %t, %v", committed, err)
	}
	requireDuplicateContent(t, src, "identical audio")
	requireDuplicateContent(t, filepath.Join(dir, "A.lrc"), "unique lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "A.txt"), "plain lyrics")
	requireDuplicateContent(t, filepath.Join(dir, "B.lrc"), "unique lyrics")
}
