package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// roots retains the descriptor-backed sandbox for services which pass absolute
// resolved paths. A resolved string must remain usable after its creator is GC'd.
var roots = struct {
	sync.RWMutex
	entries map[string]*PathSandbox
}{entries: make(map[string]*PathSandbox)}

func register(s *PathSandbox) {
	roots.Lock()
	defer roots.Unlock()
	roots.entries[s.root] = s
}

func unregister(s *PathSandbox) {
	roots.Lock()
	defer roots.Unlock()
	if roots.entries[s.root] == s {
		// Keep the boundary after Close: falling back to os.* for an old
		// resolved absolute path would bypass the registered sandbox.
		roots.entries[s.root] = nil
	}
}

// OperationRoot validates a resolved path again and returns a descriptor-based
// root. Callers must use the returned Root operation, never reopen the pathname.
// Paths outside registered media roots are configuration/utility paths.
func OperationRoot(path string) (*os.Root, string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, "", err
	}
	roots.RLock()
	var chosen string
	var sb *PathSandbox
	for base, registered := range roots.entries {
		if abs == base || strings.HasPrefix(abs, base+string(os.PathSeparator)) {
			if len(base) > len(chosen) {
				chosen = base
				sb = registered
			}
		}
	}
	roots.RUnlock()
	if chosen == "" {
		return nil, path, nil
	}
	if sb == nil {
		return nil, "", fmt.Errorf("%w: sandbox is closed", ErrStorageConfig)
	}
	rel, err := filepath.Rel(chosen, abs)
	if err != nil {
		return nil, "", err
	}
	if _, err = sb.resolve(filepath.ToSlash(rel), true, true, LiteralPath); err != nil {
		return nil, "", err
	}
	sb.handleMu.Lock()
	defer sb.handleMu.Unlock()
	if sb.handle == nil {
		return nil, "", fmt.Errorf("%w: create the storage directory before initializing its sandbox", ErrStorageConfig)
	}
	return sb.handle, rel, err
}
