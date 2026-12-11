package filemanager

import (
	"errors"
	"net/http"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
)

// StreamAudio отдает аудиофайл через http.ServeContent с поддержкой RFC 7233 partial content.
func (s *Service) StreamAudio(w http.ResponseWriter, r *http.Request, relPath string) {
	fullPath, _, err := s.ResolvePath(relPath)
	if err != nil {
		if errors.Is(err, sandbox.ErrPathTraversal) {
			http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
			return
		}
		http.Error(w, `{"error":"file not found"}`, http.StatusNotFound)
		return
	}

	file, err := safefs.Open(fullPath)
	if err != nil {
		http.Error(w, `{"error":"failed to open file"}`, http.StatusNotFound)
		return
	}
	defer file.Close()

	fi, err := file.Stat()
	if err != nil || fi.IsDir() {
		http.Error(w, `{"error":"not an audio file"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), file)
}
