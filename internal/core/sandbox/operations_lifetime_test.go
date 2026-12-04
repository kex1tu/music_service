package sandbox_test

import (
	"errors"
	"os"
	"runtime"
	"testing"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

func resolvedPathWithoutSandboxReference(t *testing.T, root string) string {
	t.Helper()
	sb, err := sandbox.NewPathSandbox(root)
	if err != nil {
		t.Fatal(err)
	}
	path, err := sb.Resolve("track.mp3", false)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOperationRootKeepsResolvedPathUsableAfterGC(t *testing.T) {
	path := resolvedPathWithoutSandboxReference(t, t.TempDir())
	runtime.GC()
	runtime.GC()
	root, rel, err := sandbox.OperationRoot(path)
	if err != nil {
		t.Fatalf("resolved path lost its sandbox after GC: %v", err)
	}
	if root == nil || rel != "track.mp3" {
		t.Fatalf("resolved path lost registered root: root=%v rel=%q", root, rel)
	}
	if err := safefs.WriteFile(path, []byte("safe"), 0600); err != nil {
		t.Fatalf("resolved path cannot be written through safefs: %v", err)
	}
	if data, err := safefs.ReadFile(path); err != nil || string(data) != "safe" {
		t.Fatalf("resolved path cannot be read through safefs: %q, %v", data, err)
	}
}

func TestPathSandboxCloseKeepsBoundaryAndReleasesHandle(t *testing.T) {
	directory := t.TempDir()
	first, err := sandbox.NewPathSandbox(directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sandbox.NewPathSandbox(directory)
	if err != nil {
		t.Fatal(err)
	}
	path, err := second.Resolve("track.mp3", false)
	if err != nil {
		t.Fatal(err)
	}
	root, _, err := sandbox.OperationRoot(path)
	if err != nil || root == nil {
		t.Fatalf("registered root: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sandbox.OperationRoot(path); err != nil {
		t.Fatalf("closing older instance unregistered current root: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sandbox.OperationRoot(path); !errors.Is(err, sandbox.ErrStorageConfig) {
		t.Fatalf("closed root must deny path, got %v", err)
	}
	if _, err := root.Stat("."); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("closed descriptor remained usable: %v", err)
	}
}

func TestPathSandboxCloseDoesNotAccumulateDescriptors(t *testing.T) {
	before, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("file descriptor inventory is unavailable")
	}
	for i := 0; i < 128; i++ {
		sb, err := sandbox.NewPathSandbox(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := sb.Close(); err != nil {
			t.Fatal(err)
		}
	}
	after, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) > len(before)+8 {
		t.Fatalf("file descriptors accumulated after 128 closed sandboxes: before=%d after=%d", len(before), len(after))
	}
}
