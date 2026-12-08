package organizer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"path/filepath"
	"strings"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
)

// NavidromeFixReport содержит статистику выполнения нормализации библиотеки.
type NavidromeFixReport struct {
	DirectoriesFixed int `json:"directories_fixed"`
	FilesPermsFixed  int `json:"files_perms_fixed"`
	TagsNormalized   int `json:"tags_normalized"`
	SinglesFixed     int `json:"singles_fixed"`
	TotalScanned     int `json:"total_scanned"`
}

// FixLibraryPermissions рекурсивно обходит медиатеку и гарантирует права 0755 для папок и 0644 для файлов.
func FixLibraryPermissions(musicRootDir string) (dirsFixed, filesFixed int, err error) {
	err = safefs.WalkDir(musicRootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // пропускаем недоступные единичные элементы без падения
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), sandbox.DuplicateRecoveryPrefix) {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}

		if d.IsDir() {
			if info.Mode().Perm() != 0755 {
				if err := safefs.Chmod(path, 0755); err == nil {
					dirsFixed++
				}
			}
		} else {
			if info.Mode().Perm() != 0644 {
				if err := safefs.Chmod(path, 0644); err == nil {
					filesFixed++
				}
			}
		}
		return nil
	})
	return dirsFixed, filesFixed, err
}

// NormalizeNavidromeLibrary проверяет всю медиатеку на наличие литеральных '\\' в артистах,
// устаревших фреймов TXXX и некорректных прав доступа, и нормализует их под стандарт Navidrome ID3v2.4.
func (s *Service) NormalizeNavidromeLibrary(ctx context.Context, onTrackNormalized func(relPath string)) (*NavidromeFixReport, error) {
	report := &NavidromeFixReport{}
	var failures []error
	musicRoot := s.musicSandbox.Root()

	err := safefs.WalkDir(musicRoot, func(fullPath string, d fs.DirEntry, walkErr error) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if walkErr != nil {
			return nil
		}

		if d.IsDir() && strings.HasPrefix(d.Name(), sandbox.DuplicateRecoveryPrefix) {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}

		report.TotalScanned++

		// 1. Проверка и нормализация прав
		if d.IsDir() {
			if info.Mode().Perm() != 0755 {
				if err := safefs.Chmod(fullPath, 0755); err == nil {
					report.DirectoriesFixed++
				}
			}
			return nil
		}

		if info.Mode().Perm() != 0644 {
			if err := safefs.Chmod(fullPath, 0644); err == nil {
				report.FilesPermsFixed++
			}
		}

		// 2. Обработка только MP3-файлов
		if !strings.EqualFold(filepath.Ext(fullPath), ".mp3") {
			return nil
		}

		relPath, relErr := s.musicSandbox.ToRelative(fullPath)
		if relErr != nil {
			return nil
		}

		fullPath, err = s.musicSandbox.Resolve(relPath, false, sandbox.LiteralPath)
		if err != nil {
			failures = append(failures, fmt.Errorf("%q: %w", relPath, err))
			return nil
		}

		// Fast read to avoid reindexing every already-normalized track.
		// The actual decision and write are repeated under the index lock.
		_, needsRewrite, _, err := navidromeTags(ctx, fullPath, relPath)
		if err != nil {
			failures = append(failures, fmt.Errorf("%q: %w", relPath, err))
			return nil
		}
		if needsRewrite {
			rewritten, singleFixed := false, false
			err := ApplyTrackChange(ctx, s.trackIndex, fullPath, fullPath, false, func() error {
				tags, needed, single, err := navidromeTags(ctx, fullPath, relPath)
				if err != nil || !needed {
					return err
				}
				if err := id3.WriteTags(fullPath, *tags, nil); err != nil {
					return err
				}
				rewritten, singleFixed = true, single
				return nil
			})
			if err != nil {
				failures = append(failures, fmt.Errorf("%q: %w", relPath, err))
			} else if rewritten {
				report.TagsNormalized++
				if singleFixed {
					report.SinglesFixed++
				}
				if onTrackNormalized != nil {
					onTrackNormalized(relPath)
				}
			}
		}

		return nil
	})

	return report, errors.Join(err, errors.Join(failures...))
}

func navidromeTags(ctx context.Context, fullPath, relPath string) (*id3.TrackTags, bool, bool, error) {
	tags, tErr := id3.ReadMetadata(ctx, fullPath, relPath)
	if tErr != nil {
		return nil, false, false, tErr
	}
	if tags == nil {
		return nil, false, false, fmt.Errorf("missing metadata")
	}

	rawFrames, err := id3.ReadRawFrames(fullPath)
	if err != nil {
		return nil, false, false, err
	}
	needsRewrite := hasLegacyNavidromeFrames(rawFrames)

	rawTitle := strings.TrimSpace(tags.Title)
	if rawTitle == "" {
		rawTitle = id3.CleanTitle("", filepath.Base(fullPath))
		if rawTitle != "" {
			tags.Title = rawTitle
		}
	}

	rawArtist := strings.TrimSpace(tags.Artist)
	rawAlbum := strings.TrimSpace(tags.Album)
	rawAlbumArtist := strings.TrimSpace(tags.AlbumArtist)
	lowerAlbum := strings.ToLower(rawAlbum)

	isSingle := rawAlbum == "" ||
		lowerAlbum == "single" ||
		lowerAlbum == "singles" ||
		lowerAlbum == "unknown album" ||
		lowerAlbum == "." ||
		strings.HasPrefix(lowerAlbum, "single - ") ||
		strings.HasPrefix(lowerAlbum, "singles - ") ||
		(rawTitle != "" && strings.EqualFold(rawAlbum, rawTitle))

	isSingleFixed := false

	// 3. Извлечение нераспарсенных соавторов из названия трека (feat. / ft. / with / при уч.)
	if rawTitle != "" {
		cleanTitle, feats := resolver.ExtractFeatFromText(rawTitle)
		if len(feats) > 0 && cleanTitle != "" {
			tags.Title = cleanTitle
			rawTitle = cleanTitle

			currentArts := id3.ParseMultiValue(tags.Artist)
			for _, f := range feats {
				fTrimmed := strings.TrimSpace(f)
				if fTrimmed != "" {
					found := false
					for _, a := range currentArts {
						if strings.EqualFold(a, fTrimmed) {
							found = true
							break
						}
					}
					if !found {
						currentArts = append(currentArts, fTrimmed)
					}
				}
			}
			tags.Artist = id3.FormatMultiValue(currentArts)
			rawArtist = tags.Artist
			needsRewrite = true
			if isSingle {
				isSingleFixed = true
			}
		}
	}

	// 4. Нормализация метаданных сингла: Album = Title, AlbumArtist = Artist
	if isSingle && rawTitle != "" {
		if tags.Album != rawTitle {
			tags.Album = rawTitle
			needsRewrite = true
			isSingleFixed = true
		}
		if rawArtist != "" && (rawAlbumArtist == "" || rawAlbumArtist != rawArtist || strings.EqualFold(rawAlbumArtist, "unknown artist")) {
			tags.AlbumArtist = rawArtist
			needsRewrite = true
			isSingleFixed = true
		}
	}

	return tags, needsRewrite, isSingleFixed, nil
}

func hasLegacyNavidromeFrames(frames []id3.RawFrame) bool {
	for _, frame := range frames {
		switch frame.ID {
		case "TPE1", "TPE2", "TCON":
			if frame.HasLiteralBackslash() {
				return true
			}
		case "TXXX":
			switch strings.ToLower(strings.TrimSpace(id3.ExtractTXXXDesc(frame.Data))) {
			case "artists", "albumartists", "album artists", "artist":
				return true
			}
		}
	}
	return false
}
