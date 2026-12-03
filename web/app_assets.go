package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

var appAssetReference = regexp.MustCompile(`(?:src|href)=["'](/app/[^"']+)["']`)

// ValidateAppAssets rejects incomplete Vite output before it is embedded or served.
func ValidateAppAssets(assets fs.FS) error {
	if assets == nil {
		return errors.New("frontend assets are missing")
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return fmt.Errorf("frontend index.html: %w", err)
	}
	if !strings.Contains(string(index), `id="root"`) {
		return errors.New("frontend index.html has no React root")
	}
	refs := appAssetReference.FindAllSubmatch(index, -1)
	if len(refs) == 0 {
		return errors.New("frontend index.html has no asset references")
	}
	for _, match := range refs {
		asset := strings.TrimPrefix(string(match[1]), "/app/")
		if !fs.ValidPath(asset) {
			return fmt.Errorf("invalid frontend asset path %q", asset)
		}
		if _, err := fs.Stat(assets, asset); err != nil {
			return fmt.Errorf("frontend asset %s: %w", asset, err)
		}
	}
	manifest, err := fs.ReadFile(assets, ".vite/manifest.json")
	if err != nil {
		return fmt.Errorf("frontend manifest: %w", err)
	}
	var entries map[string]struct {
		File   string   `json:"file"`
		CSS    []string `json:"css"`
		Assets []string `json:"assets"`
	}
	if err := json.Unmarshal(manifest, &entries); err != nil {
		return fmt.Errorf("frontend manifest: %w", err)
	}
	if len(entries) == 0 {
		return errors.New("frontend manifest is empty")
	}
	for _, entry := range entries {
		for _, name := range append(append([]string{entry.File}, entry.CSS...), entry.Assets...) {
			if !fs.ValidPath(name) {
				return fmt.Errorf("invalid manifest asset path %q", name)
			}
			if _, err := fs.Stat(assets, name); err != nil {
				return fmt.Errorf("manifest asset %s: %w", name, err)
			}
		}
	}
	return nil
}
