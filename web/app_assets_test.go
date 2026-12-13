package web

import (
	"testing"
	"testing/fstest"
)

func TestValidateAppAssets(t *testing.T) {
	assets := fstest.MapFS{
		"index.html":                 &fstest.MapFile{Data: []byte(`<div id="root"></div><script src="/music-assets/app-abc123.js"></script>`)},
		".vite/manifest.json":        &fstest.MapFile{Data: []byte(`{"index.html":{"file":"music-assets/app-abc123.js"}}`)},
		"music-assets/app-abc123.js": &fstest.MapFile{Data: []byte("valid")},
	}
	if err := ValidateAppAssets(assets); err != nil {
		t.Fatalf("complete assets rejected: %v", err)
	}
	index := assets["index.html"]
	assets["index.html"] = &fstest.MapFile{Data: []byte(`<div id="root"></div><script src="/music-assets/app-abc123.js"></script><script src="/assets/old.js"></script>`)}
	if err := ValidateAppAssets(assets); err == nil {
		t.Fatal("retired asset URL accepted")
	}
	assets["index.html"] = index
	manifest := assets[".vite/manifest.json"]
	assets[".vite/manifest.json"] = &fstest.MapFile{Data: []byte(`{"index.html":{"file":"assets/old.js"}}`)}
	assets["assets/old.js"] = &fstest.MapFile{Data: []byte("old")}
	if err := ValidateAppAssets(assets); err == nil {
		t.Fatal("retired manifest path accepted")
	}
	assets[".vite/manifest.json"] = manifest
	delete(assets, "music-assets/app-abc123.js")
	if err := ValidateAppAssets(assets); err == nil {
		t.Fatal("missing asset accepted")
	}
	delete(assets, "index.html")
	if err := ValidateAppAssets(assets); err == nil {
		t.Fatal("missing index accepted")
	}
}
