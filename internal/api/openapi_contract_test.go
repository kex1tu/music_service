package api

import (
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/config"
	"music-manager/internal/doccheck"
	"music-manager/internal/features/accounts"
	featureLyrics "music-manager/internal/features/lyrics"
	"music-manager/internal/features/audit"
	"music-manager/internal/features/downloader"
	"music-manager/internal/features/filemanager"
	"music-manager/internal/features/radar"
	"music-manager/internal/features/tageditor"
)

func TestOpenAPIRoutes(t *testing.T) {
	// Route registration needs no live services. Enable the same feature
	// modules as the server so legacy fallbacks do not affect coverage.
	cfg := &config.Config{}
	router := NewRouter(RouterParams{
		Config:            cfg,
		AuthHandler:       accounts.NewAuthHandler(cfg),
		DownloaderModule:  &downloader.Module{},
		AuditModule:       &audit.Module{},
		FileManagerModule: &filemanager.Module{},
		RadarModule:       &radar.Module{},
		TagEditorModule:   &tageditor.Module{},
		LyricsHandler:     &featureLyrics.LyricsHandler{},
	})
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := doccheck.CheckOpenAPI(root, router.(chi.Routes)); err != nil {
		t.Fatal(err)
	}
}
