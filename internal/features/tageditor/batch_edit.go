package tageditor

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
)

const maxBatchEditTracks = 100
const maxBatchCoverBytes = 5 << 20

type BatchEditCover struct {
	Scope  string `json:"scope"` // tracks or release
	Base64 string `json:"base64,omitempty"`
	URL    string `json:"url,omitempty"`
	Remove bool   `json:"remove,omitempty"`
}

type BatchEditRequest struct {
	Tracks []TrackTags     `json:"tracks"`
	Cover  *BatchEditCover `json:"cover,omitempty"`
}

type BatchEditTrackResult struct {
	Path   string `json:"path"`
	Status string `json:"status"` // saved or failed
	Error  string `json:"error,omitempty"`
}

type BatchEditResponse struct {
	Success      bool                   `json:"success"`
	TrackResults []BatchEditTrackResult `json:"track_results"`
	CoverStatus  string                 `json:"cover_status,omitempty"`
	CoverError   string                 `json:"cover_error,omitempty"`
}

func validateBatchEdit(req BatchEditRequest) error {
	if len(req.Tracks) == 0 || len(req.Tracks) > maxBatchEditTracks {
		return fmt.Errorf("tracks must contain 1 to %d entries", maxBatchEditTracks)
	}
	seen := make(map[string]bool, len(req.Tracks))
	var releaseDir string
	for _, track := range req.Tracks {
		if strings.TrimSpace(track.Path) == "" || seen[track.Path] || strings.ContainsRune(track.Path, 0) {
			return errors.New("track paths must be nonempty and unique")
		}
		seen[track.Path] = true
		if releaseDir == "" {
			releaseDir = filepath.Dir(track.Path)
		}
		if req.Cover != nil && req.Cover.Scope == "release" && filepath.Dir(track.Path) != releaseDir {
			return errors.New("release cover requires tracks in one directory")
		}
	}
	if req.Cover != nil {
		if req.Cover.Scope != "tracks" && req.Cover.Scope != "release" {
			return errors.New("cover scope must be tracks or release")
		}
		if req.Cover.Remove {
			if req.Cover.Base64 != "" || req.Cover.URL != "" {
				return errors.New("cover removal cannot specify a source")
			}
		} else if (req.Cover.Base64 == "") == (req.Cover.URL == "") {
			return errors.New("provide exactly one cover source")
		}
	}
	return nil
}

func allowedCoverURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "is1-ssl.mzstatic.com", "is2-ssl.mzstatic.com", "is3-ssl.mzstatic.com", "is4-ssl.mzstatic.com", "is5-ssl.mzstatic.com", "cdn-images.dzcdn.net", "e-cdns-images.dzcdn.net", "avatars.yandex.net", "coverartarchive.org":
		return true
	}
	return false
}

func allowedCoverRedirect(raw string, fromCAA bool) bool {
	if allowedCoverURL(raw) {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return fromCAA && (host == "archive.org" || strings.HasSuffix(host, ".archive.org"))
}

func (s *Service) loadBatchCover(ctx context.Context, source *BatchEditCover) (*id3.CoverInfo, error) {
	if source == nil {
		return nil, nil
	}
	var data []byte
	var err error
	if source.Base64 != "" {
		if len(source.Base64) > base64.StdEncoding.EncodedLen(maxBatchCoverBytes) {
			return nil, errors.New("cover exceeds 5 MiB")
		}
		data, err = base64.StdEncoding.DecodeString(source.Base64)
	} else {
		if !allowedCoverURL(source.URL) {
			return nil, errors.New("cover URL host is not allowed")
		}
		client := s.httpClient
		if client == nil {
			client = &http.Client{Timeout: 10 * time.Second}
		}
		limitedClient := *client
		limitedClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		currentURL := source.URL
		original, _ := url.Parse(source.URL)
		fromCAA := strings.EqualFold(original.Hostname(), "coverartarchive.org")
		for redirects := 0; redirects < 4; redirects++ {
			request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, currentURL, nil)
			if requestErr != nil {
				return nil, requestErr
			}
			response, requestErr := limitedClient.Do(request)
			if requestErr != nil {
				return nil, requestErr
			}
			if response.StatusCode == http.StatusOK {
				data, err = io.ReadAll(io.LimitReader(response.Body, maxBatchCoverBytes+1))
				response.Body.Close()
				break
			}
			location := response.Header.Get("Location")
			response.Body.Close()
			if response.StatusCode < 300 || response.StatusCode >= 400 || location == "" {
				return nil, fmt.Errorf("cover download status %d", response.StatusCode)
			}
			next, parseErr := request.URL.Parse(location)
			if parseErr != nil || !allowedCoverRedirect(next.String(), fromCAA) {
				return nil, errors.New("cover redirect host is not allowed")
			}
			currentURL = next.String()
		}
	}
	if err != nil || len(data) == 0 || len(data) > maxBatchCoverBytes {
		return nil, errors.New("invalid cover data or size")
	}
	optimized, mime := id3.OptimizeCoverForID3(data, 1000, 85)
	if len(optimized) == 0 || mime != "image/jpeg" {
		return nil, errors.New("unsupported cover image")
	}
	return &id3.CoverInfo{MimeType: mime, Data: optimized}, nil
}

func (s *Service) validateReleaseSelection(tracks []TrackTags) error {
	if s.musicSandbox == nil {
		return ErrSandboxViolation
	}
	dir := filepath.Dir(tracks[0].Path)
	full, err := s.musicSandbox.Resolve(dir, true, sandbox.LiteralPath)
	if err != nil {
		return err
	}
	entries, err := safefs.ReadDir(full)
	if err != nil {
		return err
	}
	selected := make(map[string]bool, len(tracks))
	for _, track := range tracks {
		selected[track.Path] = true
	}
	for _, entry := range entries {
		if strings.EqualFold(filepath.Ext(entry.Name()), ".mp3") && !selected[filepath.Join(dir, entry.Name())] {
			return errors.New("release cover requires every MP3 in the directory")
		}
	}
	return nil
}

func (s *Service) writeBatchCover(relative string, data []byte) error {
	path, err := s.musicSandbox.Resolve(relative, false, sandbox.LiteralPath)
	if err != nil {
		return err
	}
	if _, err := safefs.Stat(filepath.Dir(path)); err != nil {
		return err
	}

	// Preserve the existing sidecar's access mode. New media-library covers
	// use the same 0644 mode as the organizer's existing cover writers.
	perm := os.FileMode(0644)
	if info, statErr := safefs.Lstat(path); statErr == nil {
		if !info.Mode().IsRegular() {
			return errors.New("cover destination is not a regular file")
		}
		perm = info.Mode().Perm()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	f, err := safefs.CreateTemp(filepath.Dir(path), ".cover-write-*.tmp")
	if err != nil {
		return err
	}
	defer safefs.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return safefs.Rename(f.Name(), path)
}

// BatchEditTags writes selected library tracks without invoking organizer.
// Each result is independent; a failed track leaves other successful tracks in place.
func (s *Service) BatchEditTags(ctx context.Context, req BatchEditRequest) (*BatchEditResponse, error) {
	if err := validateBatchEdit(req); err != nil {
		return nil, err
	}
	if s.musicSandbox == nil {
		return nil, ErrSandboxViolation
	}
	resolved := make(map[string]bool, len(req.Tracks))
	for _, track := range req.Tracks {
		full, err := s.musicSandbox.Resolve(track.Path, false, sandbox.LiteralPath)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrSandboxViolation, err)
		}
		if !strings.EqualFold(filepath.Ext(full), ".mp3") {
			return nil, ErrInvalidPath
		}
		if resolved[full] {
			return nil, errors.New("track paths must be unique after normalization")
		}
		resolved[full] = true
	}
	if req.Cover != nil && req.Cover.Scope == "release" {
		if err := s.validateReleaseSelection(req.Tracks); err != nil {
			return nil, err
		}
	}
	if req.Cover != nil && req.Cover.Remove {
		return s.removeBatchCovers(ctx, req)
	}
	cover, err := s.loadBatchCover(ctx, req.Cover)
	if err != nil {
		return nil, err
	}
	response := &BatchEditResponse{Success: true, TrackResults: make([]BatchEditTrackResult, 0, len(req.Tracks))}
	for _, track := range req.Tracks {
		result := BatchEditTrackResult{Path: track.Path, Status: "saved"}
		if err := ctx.Err(); err != nil {
			result.Status, result.Error = "failed", err.Error()
		} else if err := s.saveLibraryTags(ctx, track, cover); err != nil {
			result.Status, result.Error = "failed", err.Error()
		} else if cover != nil {
			sidecar := strings.TrimSuffix(track.Path, filepath.Ext(track.Path)) + ".jpg"
			if err := s.writeBatchCover(sidecar, cover.Data); err != nil {
				result.Status, result.Error = "failed", fmt.Sprintf("tags saved; cover file: %v", err)
			}
		}
		if result.Status != "saved" {
			response.Success = false
		}
		response.TrackResults = append(response.TrackResults, result)
	}
	if cover != nil {
		response.CoverStatus = "saved"
		if req.Cover.Scope == "tracks" && !response.Success {
			response.CoverStatus = "failed"
			for _, result := range response.TrackResults {
				if result.Status == "saved" {
					response.CoverStatus = "partial"
					break
				}
			}
		}
		if req.Cover.Scope == "release" {
			if !response.Success {
				response.CoverStatus = "skipped"
				response.CoverError = "a selected track failed; shared cover was not changed"
			} else {
				coverPath := filepath.Join(filepath.Dir(req.Tracks[0].Path), "cover.jpg")
				if err := s.writeBatchCover(coverPath, cover.Data); err != nil {
					response.Success = false
					response.CoverStatus = "failed"
					response.CoverError = err.Error()
				}
			}
		}
	}
	return response, nil
}

// removeBatchCovers is deliberately cover-only. The request's track tags are
// not used for writes; a concurrent editor's current ID3 metadata survives.
func (s *Service) removeBatchCovers(ctx context.Context, req BatchEditRequest) (*BatchEditResponse, error) {
	if s.trackIndex == nil {
		return nil, errors.New("library track index not configured")
	}
	response := &BatchEditResponse{Success: true, CoverStatus: "saved", TrackResults: make([]BatchEditTrackResult, 0, len(req.Tracks))}
	for _, track := range req.Tracks {
		result := BatchEditTrackResult{Path: track.Path, Status: "saved"}
		if err := s.removeTrackCover(ctx, track.Path); err != nil {
			result.Status, result.Error = "failed", err.Error()
			response.Success = false
		}
		response.TrackResults = append(response.TrackResults, result)
	}
	if !response.Success {
		response.CoverStatus = "failed"
		for _, result := range response.TrackResults {
			if result.Status == "saved" {
				response.CoverStatus = "partial"
				break
			}
		}
		if req.Cover.Scope == "release" {
			response.CoverError = "a selected track failed; shared cover was not removed"
		}
		return response, nil
	}
	if req.Cover.Scope == "release" {
		if err := s.removeSharedCover(ctx, req.Tracks); err != nil {
			response.Success = false
			response.CoverStatus, response.CoverError = "partial", err.Error()
		}
	}
	return response, nil
}

func (s *Service) removeTrackCover(ctx context.Context, relative string) error {
	full, err := s.musicSandbox.Resolve(relative, false, sandbox.LiteralPath)
	if err != nil {
		return err
	}
	if actual, err := s.musicSandbox.ToRelative(full); err != nil || actual != relative {
		return ErrInvalidPath
	}
	lock := s.getDirLock(filepath.Dir(full))
	lock.Lock()
	defer lock.Unlock()
	return s.trackIndex.ChangeTrack(ctx, full, full, false, func() error {
		unlock := safefs.LockMediaMutation()
		defer unlock()
		if err := safefs.CheckAlbumRecovery(filepath.Dir(full)); err != nil {
			return err
		}
		info, err := safefs.Lstat(full)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return ErrInvalidPath
		}
		entries, err := safefs.ReadDir(filepath.Dir(full))
		if err != nil {
			return err
		}
		stem := strings.TrimSuffix(filepath.Base(full), filepath.Ext(full))
		shared := strings.EqualFold(stem, "cover") || strings.EqualFold(stem, "folder")
		for _, entry := range entries {
			other := entry.Name()
			if other != filepath.Base(full) && strings.EqualFold(filepath.Ext(other), ".mp3") && strings.EqualFold(strings.TrimSuffix(other, filepath.Ext(other)), stem) {
				shared = true
			}
		}
		if err := id3.RemoveCover(full); err != nil {
			return err
		}
		if shared {
			// A shared sidecar still belongs to another track or the album.
			return nil
		}
		base := strings.TrimSuffix(relative, filepath.Ext(relative))
		for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
			if err := s.removeCoverFile(base + ext); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) removeCoverFile(relative string) error {
	full, err := s.musicSandbox.Resolve(relative, false, sandbox.LiteralPath)
	if err != nil {
		return err
	}
	info, err := safefs.Lstat(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("cover path is not a regular file")
	}
	return safefs.Remove(full)
}

func (s *Service) removeSharedCover(ctx context.Context, tracks []TrackTags) error {
	full, err := s.musicSandbox.Resolve(tracks[len(tracks)-1].Path, false, sandbox.LiteralPath)
	if err != nil {
		return err
	}
	dir := filepath.Dir(tracks[0].Path)
	lock := s.getDirLock(filepath.Dir(full))
	lock.Lock()
	defer lock.Unlock()
	return s.trackIndex.ChangeTrack(ctx, full, full, false, func() error {
		unlock := safefs.LockMediaMutation()
		defer unlock()
		if err := safefs.CheckAlbumRecovery(filepath.Dir(full)); err != nil {
			return err
		}
		// Recheck under the same media/index lock before deleting a shared file.
		if err := s.validateReleaseSelection(tracks); err != nil {
			return err
		}
		for _, track := range tracks {
			absolute, err := s.musicSandbox.Resolve(track.Path, false, sandbox.LiteralPath)
			if err != nil {
				return err
			}
			info, err := safefs.Lstat(absolute)
			if err != nil || !info.Mode().IsRegular() {
				return errors.New("release membership changed")
			}
			tags, err := id3.ReadTags(absolute, track.Path)
			if err != nil || tags.HasCover {
				return errors.New("track artwork changed during removal")
			}
		}
		for _, name := range []string{"cover.jpg", "cover.jpeg", "cover.png", "folder.jpg", "folder.png"} {
			if err := s.removeCoverFile(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
		// All selected tracks have succeeded and membership is still complete;
		// case-variant stems and reserved track artwork may now be removed.
		for _, track := range tracks {
			base := strings.TrimSuffix(track.Path, filepath.Ext(track.Path))
			for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
				if err := s.removeCoverFile(base + ext); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
