package web

import (
	"testing"
	"testing/fstest"
)

func TestValidateAppAssets(t *testing.T) {
	assets := fstest.MapFS{
		"index.html":           &fstest.MapFile{Data: []byte(`<div id="root"></div><script src="/app/assets/app-abc123.js"></script>`)},
		".vite/manifest.json":  &fstest.MapFile{Data: []byte(`{"index.html":{"file":"assets/app-abc123.js"}}`)},
		"assets/app-abc123.js": &fstest.MapFile{Data: []byte("valid")},
	}
	if err := ValidateAppAssets(assets); err != nil {
		t.Fatalf("complete assets rejected: %v", err)
	}
	delete(assets, "assets/app-abc123.js")
	if err := ValidateAppAssets(assets); err == nil {
		t.Fatal("missing asset accepted")
	}
	delete(assets, "index.html")
	if err := ValidateAppAssets(assets); err == nil {
		t.Fatal("missing index accepted")
	}
}
