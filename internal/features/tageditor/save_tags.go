package tageditor

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"music-manager/internal/core/safefs"
	"music-manager/internal/id3"
	"music-manager/internal/services/organizer"
)

// SaveTags записывает теги в один файл с соблюдением стандарта ID3v2.4 и null-byte разделителей.
func (s *Service) SaveTags(ctx context.Context, tags TrackTags) error {
	fullPath, isTmp, err := s.ResolvePath(tags.Path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(fullPath), ".mp3") {
		return ErrInvalidPath
	}

	dirLock := s.getDirLock(filepath.Dir(fullPath))
	dirLock.Lock()
	defer dirLock.Unlock()

	info, err := safefs.Stat(fullPath)
	if err != nil {
		return fmt.Errorf("check track file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return ErrInvalidPath
	}

	write := func() error {
		if err := id3.WriteTags(fullPath, tags, nil); err != nil {
			return fmt.Errorf("failed to write tags: %w", err)
		}
		return nil
	}
	if isTmp {
		return write()
	}
	if s.trackIndex == nil {
		return errors.New("library track index not configured")
	}
	return s.trackIndex.ChangeTrack(ctx, fullPath, fullPath, false, write)
}

// BatchSaveTags выполняет согласованное сохранение метаданных и раскладку дорожек альбома.
func (s *Service) BatchSaveTags(ctx context.Context, req BatchSaveRequest) (*BatchSaveResponse, error) {
	if s.organizer == nil {
		return nil, errors.New("organizer service not configured")
	}

	if !s.organizer.HasTrackChanger() {
		return nil, errors.New("organizer track index not configured")
	}

	// Нормализация одиночного трека (сингла): подтягивание полей альбома из трека
	if len(req.Tracks) == 1 {
		t := &req.Tracks[0]
		if strings.TrimSpace(req.Album.AlbumArtist) == "" && strings.TrimSpace(t.Artist) != "" {
			req.Album.AlbumArtist = strings.TrimSpace(t.Artist)
		}
		if strings.TrimSpace(req.Album.Album) == "" || strings.EqualFold(req.Album.Album, "single") || strings.EqualFold(req.Album.Album, "singles") {
			if strings.TrimSpace(t.Title) != "" {
				req.Album.Album = strings.TrimSpace(t.Title)
			}
		}
		if (req.Album.Year == nil || *req.Album.Year == 0) && t.Year > 0 {
			yr := t.Year
			req.Album.Year = &yr
		}
		if strings.TrimSpace(req.Album.Genre) == "" && strings.TrimSpace(t.Genre) != "" {
			req.Album.Genre = strings.TrimSpace(t.Genre)
		}
	}

	if err := s.applyBatchTrackEdits(ctx, req.Tracks, req.TrackEdits, req.CoverUploads); err != nil {
		return nil, err
	}

	// Каскадное распространение полей альбома на треки, если они пустые
	for i := range req.Tracks {
		edit := req.TrackEdits[req.Tracks[i].Path]
		if strings.TrimSpace(req.Tracks[i].Album) == "" {
			if strings.TrimSpace(req.Album.Album) != "" && !strings.EqualFold(req.Album.Album, "singles") && !strings.EqualFold(req.Album.Album, "single") {
				req.Tracks[i].Album = strings.TrimSpace(req.Album.Album)
			} else if strings.TrimSpace(req.Tracks[i].Title) != "" {
				req.Tracks[i].Album = strings.TrimSpace(req.Tracks[i].Title)
			}
		} else if strings.EqualFold(req.Tracks[i].Album, "single") || strings.EqualFold(req.Tracks[i].Album, "singles") {
			if strings.TrimSpace(req.Tracks[i].Title) != "" {
				req.Tracks[i].Album = strings.TrimSpace(req.Tracks[i].Title)
			}
		}
		if strings.TrimSpace(req.Tracks[i].AlbumArtist) == "" {
			req.Tracks[i].AlbumArtist = strings.TrimSpace(req.Album.AlbumArtist)
		}
		if req.Album.Year != nil && *req.Album.Year > 0 && req.Tracks[i].Year == 0 && !edit.ClearYear {
			req.Tracks[i].Year = *req.Album.Year
		}
		if strings.TrimSpace(req.Album.Genre) != "" && strings.TrimSpace(req.Tracks[i].Genre) == "" && !edit.ClearGenre {
			req.Tracks[i].Genre = strings.TrimSpace(req.Album.Genre)
		}
	}

	// Если CoverBase64 пустой, но передан CoverURL (онлайн-обложка из мультисервисной галереи), скачиваем на сервере
	coverB64 := req.CoverBase64
	if strings.TrimSpace(coverB64) == "" && strings.TrimSpace(req.CoverURL) != "" && strings.HasPrefix(strings.ToLower(req.CoverURL), "http") {
		if data, err := s.downloadImage(ctx, req.CoverURL); err == nil && len(data) > 0 {
			coverB64 = base64.StdEncoding.EncodeToString(data)
		}
	}

	move := s.organizer.MoveAlbum
	if contextual, ok := s.organizer.(interface {
		MoveAlbumContext(context.Context, string, string, string, []id3.TrackTags, string) (*organizer.OrganizerResult, error)
	}); ok {
		move = func(dir, album, artist string, tracks []id3.TrackTags, cover string) (*organizer.OrganizerResult, error) {
			return contextual.MoveAlbumContext(ctx, dir, album, artist, tracks, cover)
		}
	}
	var res *organizer.OrganizerResult
	var err error
	if req.TargetAlbumPath != "" {
		if contextual, ok := s.organizer.(interface {
			MoveAlbumIntoContext(context.Context, string, string, string, []id3.TrackTags, string) (*organizer.OrganizerResult, error)
		}); ok {
			res, err = contextual.MoveAlbumIntoContext(ctx, req.TargetAlbumPath, req.Album.Album, req.Album.AlbumArtist, req.Tracks, coverB64)
		} else {
			res, err = s.organizer.MoveAlbumInto(req.TargetAlbumPath, req.Album.Album, req.Album.AlbumArtist, req.Tracks, coverB64)
		}
	} else {
		res, err = move(req.SourceDir, req.Album.Album, req.Album.AlbumArtist, req.Tracks, coverB64)
	}
	if err != nil {
		return nil, fmt.Errorf("organizer move album failed: %w", err)
	}

	response := &BatchSaveResponse{
		Success:        res.Complete(),
		TrackResults:   res.TrackResults,
		DestinationDir: res.DestinationDir,
		Tracks:         res.Tracks,
	}
	return response, nil
}

// Resolve and validate all explicit artwork before moving any track.
func (s *Service) applyBatchTrackEdits(ctx context.Context, tracks []TrackTags, edits map[string]BatchTrackEdit, uploads map[string]string) error {
	if len(edits) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	byPath := make(map[string]*TrackTags, len(tracks))
	for i := range tracks {
		path := tracks[i].Path
		if _, repeated := byPath[path]; repeated {
			byPath[path] = nil
		} else {
			byPath[path] = &tracks[i]
		}
	}
	covers := make(map[string]*id3.CoverInfo)
	coverBytes := 0
	for path, edit := range edits {
		track := byPath[path]
		if track == nil || (edit.RemoveCover && (edit.CoverUpload != "" || edit.CoverURL != "")) {
			return fmt.Errorf("%w: %q", ErrInvalidTrackEdits, path)
		}
		track.ExplicitImportEdit = true
		if edit.ClearYear {
			track.Year = 0
		}
		if edit.ClearGenre {
			track.Genre = ""
		}
		if edit.RemoveCover {
			track.CoverEdit = &id3.CoverInfo{}
			continue
		}
		key := edit.CoverURL
		var upload string
		if edit.CoverUpload != "" {
			var exists bool
			upload, exists = uploads[edit.CoverUpload]
			if !exists || upload == "" {
				return fmt.Errorf("%w: обложка не передана для %q", ErrInvalidTrackEdits, path)
			}
			key = "upload:" + edit.CoverUpload
		}
		if key == "" {
			continue
		}
		if covers[key] == nil {
			cover, err := s.resolveBatchCover(ctx, upload, edit.CoverURL)
			if err != nil {
				return err
			}
			coverBytes += len(cover.Data)
			if coverBytes > 20*1024*1024 {
				return fmt.Errorf("%w: общий размер обложек превышает 20 МиБ", ErrInvalidTrackEdits)
			}
			covers[key] = cover
		}
		track.CoverEdit = covers[key]
	}
	return nil
}

func (s *Service) resolveBatchCover(ctx context.Context, upload, coverURL string) (*id3.CoverInfo, error) {
	var data []byte
	var err error
	if upload != "" {
		raw := upload
		if strings.HasPrefix(raw, "data:") {
			_, raw, _ = strings.Cut(raw, ",")
		}
		data, err = base64.StdEncoding.DecodeString(raw)
	} else {
		data, err = s.downloadBatchCover(ctx, coverURL)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось получить обложку: %v", ErrInvalidTrackEdits, err)
	}
	data, mime := id3.OptimizeCoverForID3(data, 0, 0)
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: не удалось прочитать изображение обложки", ErrInvalidTrackEdits)
	}
	return &id3.CoverInfo{Data: data, MimeType: mime}, nil
}
