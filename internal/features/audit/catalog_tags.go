package audit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
)

func (s *Service) CatalogMatchTrack(ctx context.Context, path, title, artist string) (*TrackCatalogMatchResult, error) {
	var currentItem struct {
		Path        string  `json:"path"`
		Title       string  `json:"title"`
		Artist      string  `json:"artist"`
		Album       string  `json:"album"`
		Year        int     `json:"year"`
		TrackNumber int     `json:"track_number"`
		Duration    float64 `json:"duration"`
	}

	if path != "" {
		currentItem.Path = path
		tr, _ := s.repo.GetTrackForTagAuditByPath(ctx, path)
		if tr != nil {
			currentItem.Title = tr.Title
			currentItem.Artist = tr.Artist
			currentItem.Album = tr.Album
			currentItem.Year = tr.Year
			currentItem.TrackNumber = tr.TrackNumber
			currentItem.Duration = tr.Duration
		}
	}

	var version string
	if path != "" && s.musicSandbox != nil {
		if full, err := s.musicSandbox.Resolve(path, false, sandbox.LiteralPath); err == nil {
			if tags, err := id3.ReadTags(full, path); err == nil {
				currentItem.Title, currentItem.Artist, currentItem.Album = tags.Title, tags.Artist, tags.Album
				currentItem.Year, currentItem.TrackNumber, currentItem.Duration = tags.Year, tags.TrackNumber, tags.Duration
				version = tagVersion(tags)
			}
		}
	}
	if currentItem.Title == "" {
		currentItem.Title = title
	}
	if currentItem.Artist == "" {
		currentItem.Artist = artist
	}

	query := fmt.Sprintf("%s %s", resolver.ExtractPrimaryArtist(currentItem.Artist), resolver.CleanQueryText(currentItem.Title))
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("%w: missing search query", ErrInvalidRequest)
	}

	var matches []CatalogTrackMatch
	seen := make(map[string]bool)
	var mu sync.Mutex

	addMatch := func(m CatalogTrackMatch) {
		key := strings.ToLower(fmt.Sprintf("%s|%s|%s", m.Artist, m.Title, m.Album))
		if !seen[key] {
			seen[key] = true
			matches = append(matches, m)
		}
	}

	searchCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	var wg sync.WaitGroup

	if s.yandex != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ymTracks, err := s.yandex.SearchTrack(searchCtx, query); err == nil {
				mu.Lock()
				for _, yt := range ymTracks {
					if len(matches) >= 30 {
						break
					}
					artists := yt.AllArtistNames()
					albumTitle := ""
					year := 0
					coverURL := ""
					trackNum := yt.TrackPosition
					if trackNum <= 0 {
						trackNum = 1
					}
					if len(yt.Albums) > 0 {
						albumTitle = yt.Albums[0].Title
						year = yt.Albums[0].Year
						coverURL = yt.Albums[0].BestCoverURL()
					}
					addMatch(CatalogTrackMatch{
						Source:      "yandex",
						Title:       yt.Title,
						Artist:      id3.FormatMultiValue(artists),
						Artists:     artists,
						Album:       albumTitle,
						Year:        year,
						TrackNumber: trackNum,
						Duration:    int(yt.DurationMs / 1000),
						CoverURL:    coverURL,
					})
				}
				mu.Unlock()
			}
		}()
	}

	if s.deezer != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if dzTracks, err := s.deezer.SearchTracks(searchCtx, query); err == nil {
				mu.Lock()
				for _, dt := range dzTracks {
					if len(matches) >= 30 {
						break
					}
					var artists []string
					if len(dt.Contributors) > 0 {
						for _, c := range dt.Contributors {
							if c.Name != "" {
								artists = append(artists, c.Name)
							}
						}
					}
					if len(artists) == 0 && dt.Artist.Name != "" {
						artists = []string{dt.Artist.Name}
					}
					albumTitle := ""
					year := 0
					coverURL := ""
					if dt.Album != nil {
						albumTitle = dt.Album.Title
						year = dt.Album.ReleaseYear()
						coverURL = dt.Album.BestCoverURL()
					}
					pos := dt.TrackPosition
					if pos <= 0 {
						pos = 1
					}
					addMatch(CatalogTrackMatch{
						Source:      "deezer",
						Title:       dt.Title,
						Artist:      id3.FormatMultiValue(artists),
						Artists:     artists,
						Album:       albumTitle,
						Year:        year,
						TrackNumber: pos,
						Duration:    dt.Duration,
						CoverURL:    coverURL,
					})
				}
				mu.Unlock()
			}
		}()
	}

	if s.itunes != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if itunesResults, err := s.itunes.SearchTracks(searchCtx, query); err == nil {
				mu.Lock()
				for _, im := range itunesResults {
					if len(matches) >= 30 {
						break
					}
					addMatch(CatalogTrackMatch{
						Source:      "itunes",
						Title:       im.Title,
						Artist:      id3.FormatMultiValue(im.Artists),
						Artists:     im.Artists,
						Album:       im.Album,
						Year:        im.Year,
						TrackNumber: im.TrackNumber,
						Duration:    im.Duration,
						CoverURL:    im.CoverURL,
					})
				}
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	for i := range matches {
		matches[i].MatchScore = resolver.ComputeCatalogMatchScore(
			currentItem.Title,
			currentItem.Artist,
			currentItem.Duration,
			resolver.CatalogCandidate{
				Title:    matches[i].Title,
				Artist:   matches[i].Artist,
				Duration: matches[i].Duration,
			},
		)
	}

	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].MatchScore > matches[j].MatchScore
	})

	if len(matches) > 0 && matches[0].MatchScore >= 65 {
		matches[0].IsBestFeat = true
	}

	return &TrackCatalogMatchResult{
		TagVersion: version,
		Current: currentItem,
		Matches: matches,
	}, nil
}

func (s *Service) CatalogMatchAlbumDetails(ctx context.Context, folderPath string) (*AlbumCatalogMatchResponse, error) {
	fullDir, err := s.musicSandbox.Resolve(folderPath, false, sandbox.LiteralPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFolderNotFound, err)
	}

	info, err := safefs.Stat(fullDir)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.IsDir()) {
		return nil, ErrFolderNotFound
	}
	if err != nil {
		return nil, err
	}
	entries, err := safefs.ReadDir(fullDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFolderNotFound
	}
	if err != nil {
		return nil, err
	}

	type localTrack struct {
		relPath     string
		fullPath    string
		title       string
		artist      string
		trackNumber int
		version string
	}

	var localTracks []localTrack
	detectedAlbum := ""
	detectedArtist := ""

	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".mp3") {
			continue
		}
		mp3Path := filepath.Join(fullDir, e.Name())
		rel, _ := s.musicSandbox.ToRelative(mp3Path)
		tags, _ := id3.ReadTags(mp3Path, rel)

		tit := e.Name()
		art := ""
		num := 1
		version := ""
		if tags != nil {
			version = tagVersion(tags)
			if tags.Title != "" {
				tit = tags.Title
			}
			art = tags.Artist
			if tags.TrackNumber > 0 {
				num = tags.TrackNumber
			}
			if detectedAlbum == "" && tags.Album != "" && !strings.EqualFold(tags.Album, "singles") && !strings.EqualFold(tags.Album, "single") {
				detectedAlbum = tags.Album
			}
			if detectedArtist == "" {
				if tags.AlbumArtist != "" {
					detectedArtist = tags.AlbumArtist
				} else if tags.Artist != "" {
					detectedArtist = resolver.ExtractPrimaryArtist(tags.Artist)
				}
			}
		}

		localTracks = append(localTracks, localTrack{
			relPath:     rel,
			fullPath:    mp3Path,
			title:       tit,
			artist:      art,
			trackNumber: num,
			version: version,
		})
	}

	sort.Slice(localTracks, func(i, j int) bool {
		return localTracks[i].trackNumber < localTracks[j].trackNumber
	})

	if len(localTracks) == 0 {
		return nil, fmt.Errorf("%w: no mp3 tracks found", ErrFileNotFound)
	}

	if detectedAlbum == "" {
		detectedAlbum = filepath.Base(fullDir)
	}

	searchQuery := fmt.Sprintf("%s %s", detectedArtist, detectedAlbum)
	var matchedDeezerAlbum *resolver.DeezerAlbum

	if s.deezer != nil {
		albums, sErr := s.deezer.SearchAlbums(ctx, searchQuery)
		if sErr == nil && len(albums) > 0 {
			fullAlbum, gErr := s.deezer.GetAlbum(ctx, strconv.FormatInt(albums[0].ID, 10))
			if gErr == nil {
				matchedDeezerAlbum = fullAlbum
			}
		}
	}

	if matchedDeezerAlbum == nil || matchedDeezerAlbum.Tracks == nil || len(matchedDeezerAlbum.Tracks.Data) == 0 {
		return nil, fmt.Errorf("%w: album not found in catalog for %q", ErrAlbumNotFound, searchQuery)
	}

	catalogTracks := matchedDeezerAlbum.Tracks.Data
	catalogCover := matchedDeezerAlbum.BestCoverURL()
	catalogGenre := id3.CanonicalizeGenre(matchedDeezerAlbum.PrimaryGenre())
	catalogYear := matchedDeezerAlbum.ReleaseYear()

	type detailedTrackInfo struct {
		contributors []resolver.DeezerArtist
	}
	trackDetails := make([]detailedTrackInfo, len(catalogTracks))
	if s.deezer != nil {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 3) // Защита от Rate-Limit: максимум 3 параллельных запроса
		for i, ct := range catalogTracks {
			if ct.ID <= 0 {
				continue
			}
			wg.Add(1)
			go func(idx int, trackID int64) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				tCtx, tCancel := context.WithTimeout(ctx, 3*time.Second)
				defer tCancel()
				if tr, trErr := s.deezer.GetTrack(tCtx, strconv.FormatInt(trackID, 10)); trErr == nil && tr != nil {
					trackDetails[idx] = detailedTrackInfo{contributors: tr.Contributors}
				}
			}(i, ct.ID)
		}
		wg.Wait()
	}

	var diffs []AlbumCatalogTrackDiff
	for i, lt := range localTracks {
		var matchedCatTrack *resolver.DeezerTrack
		catTrackIndex := -1
		for cIdx, ct := range catalogTracks {
			cPos := ct.TrackPosition
			if cPos <= 0 {
				cPos = 1
			}
			if cPos == lt.trackNumber {
				cCopy := ct
				matchedCatTrack = &cCopy
				catTrackIndex = cIdx
				break
			}
		}

		if matchedCatTrack == nil && i < len(catalogTracks) {
			cCopy := catalogTracks[i]
			matchedCatTrack = &cCopy
			catTrackIndex = i
		}

		diffItem := AlbumCatalogTrackDiff{
			TrackNumber: lt.trackNumber,
			LocalTitle:  lt.title,
			LocalArtist: lt.artist,
			LocalPath:   lt.relPath,
			TagVersion: lt.version,
		}

		if matchedCatTrack != nil {
			catArt := matchedCatTrack.Artist.Name
			var catArtists []string
			var contribs []resolver.DeezerArtist
			if catTrackIndex >= 0 && catTrackIndex < len(trackDetails) && len(trackDetails[catTrackIndex].contributors) > 0 {
				contribs = trackDetails[catTrackIndex].contributors
			} else if len(matchedCatTrack.Contributors) > 0 {
				contribs = matchedCatTrack.Contributors
			}

			if len(contribs) > 0 {
				for _, c := range contribs {
					if c.Name != "" {
						catArtists = append(catArtists, c.Name)
					}
				}
			}
			if len(catArtists) == 0 && catArt != "" {
				catArtists = []string{catArt}
			}

			diffItem.CatalogTitle = matchedCatTrack.Title
			diffItem.CatalogArtist = id3.FormatMultiValue(catArtists)
			diffItem.CatalogArtists = catArtists
			diffItem.CatalogDuration = matchedCatTrack.Duration
			diffItem.CatalogTrackNumber = matchedCatTrack.TrackPosition
			diffItem.IsMatched = true
		}

		diffs = append(diffs, diffItem)
	}

	return &AlbumCatalogMatchResponse{
		FolderPath:      folderPath,
		AlbumTitle:      detectedAlbum,
		AlbumArtist:     detectedArtist,
		CatalogAlbum:    matchedDeezerAlbum.Title,
		CatalogArtist:   matchedDeezerAlbum.Artist.Name,
		CatalogCoverURL: catalogCover,
		CatalogYear:     catalogYear,
		CatalogGenre:    catalogGenre,
		Source:          "deezer",
		Tracks:          diffs,
	}, nil
}

func (s *Service) ApplyCatalogTags(ctx context.Context, req ApplyCatalogTagsRequest) error {
	fullPath, err := s.musicSandbox.Resolve(req.Path, false, sandbox.LiteralPath)
	if err != nil {
		if errors.Is(err, sandbox.ErrPathTraversal) {
			return ErrSandboxViolation
		}
		return fmt.Errorf("%w: %v", ErrFileNotFound, err)
	}

	if info, err := safefs.Stat(fullPath); errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return ErrFileNotFound
	} else if err != nil {
		return err
	}
	if req.requireVersion || req.ExpectedVersion != "" {
		if err := checkCatalogVersion(fullPath, req.Path, req.ExpectedVersion); err != nil {
			return err
		}
	}
	coverInfo, err := s.fetchCatalogCover(ctx, req.CoverURL)
	if err != nil {
		return err
	}

	_, err = s.mutateLibraryTags(ctx, fullPath, req.Path, coverInfo, func(tags *id3.TrackTags) error {
		if (req.requireVersion || req.ExpectedVersion != "") && req.ExpectedVersion != tagVersion(tags) {
			return ErrAuditConflict
		}
		if req.Title != "" {
			tags.Title = req.Title
		}
		if req.Artist != "" {
			tags.Artist = req.Artist
		}
		if req.Album != "" {
			tags.Album = req.Album
		}
		if req.Year > 0 {
			tags.Year = req.Year
		}
		if req.TrackNumber > 0 {
			tags.TrackNumber = req.TrackNumber
		}
		if strings.TrimSpace(tags.AlbumArtist) == "" {
			tags.AlbumArtist = resolver.ExtractPrimaryArtist(tags.Artist)
		}
		return nil
	})
	if err != nil {
		return err
	}

	return publishMissingCatalogCover(filepath.Dir(fullPath), coverInfo)
}

func checkCatalogVersion(fullPath, relPath, expected string) error {
	if expected == "" {
		return ErrAuditConflict
	}
	tags, err := id3.ReadTags(fullPath, relPath)
	if err != nil {
		return err
	}
	if tagVersion(tags) != expected {
		return ErrAuditConflict
	}
	return nil
}

func (s *Service) fetchCatalogCover(ctx context.Context, coverURL string) (*id3.CoverInfo, error) {
	if coverURL == "" {
		return nil, nil
	}
	data, _, err := downloadImageWithMime(ctx, s.httpClient, coverURL)
	if err != nil {
		return nil, fmt.Errorf("download catalog cover: %w", err)
	}
	// The response header is not proof of an image. Reject invalid or
	// unembeddable data before any tag write: WriteTags replaces APIC when
	// supplied a non-empty cover, even if its optimizer cannot decode it.
	_, format, err := id3.ValidateCoverImage(data)
	if err != nil {
		return nil, fmt.Errorf("invalid catalog cover: %w", err)
	}
	mime := "image/jpeg"
	switch format {
	case "jpeg":
	case "png":
		mime = "image/png"
	default:
		return nil, fmt.Errorf("unsupported catalog cover format: %s", format)
	}
	if optimized, _ := id3.OptimizeCoverForID3(data, id3.DefaultCoverMaxDimension, id3.DefaultCoverQuality); len(optimized) == 0 {
		return nil, fmt.Errorf("catalog cover cannot be embedded")
	}
	return &id3.CoverInfo{Data: data, MimeType: mime}, nil
}

// Exclusive creation prevents a concurrent publisher from overwriting an
// existing cover, including one created between lookup and publication.
func publishMissingCatalogCover(dir string, cover *id3.CoverInfo) error {
	if cover == nil || len(cover.Data) == 0 {
		return nil
	}
	name := "cover.jpg"
	if cover.MimeType == "image/png" {
		name = "cover.png"
	}
	path := filepath.Join(dir, name)
	f, err := safefs.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := f.Write(cover.Data)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return errors.Join(err, safefs.Remove(path))
	}
	return nil
}

func (s *Service) ApplyCatalogAlbum(ctx context.Context, req ApplyCatalogAlbumRequest) (*FixBatchResponse, error) {
	fullDir, err := s.musicSandbox.Resolve(req.FolderPath, false, sandbox.LiteralPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFolderNotFound, err)
	}

	if info, err := safefs.Stat(fullDir); err != nil || !info.IsDir() {
		return nil, ErrFolderNotFound
	}
	var errs []string
	valid := make([]ApplyCatalogAlbumTrackItem, 0, len(req.Tracks))
	seen := make(map[string]bool)
	for _, tr := range req.Tracks {
		fullPath, err := s.musicSandbox.Resolve(tr.Path, false, sandbox.LiteralPath)
		if err == nil && (filepath.Dir(fullPath) != fullDir || seen[fullPath]) {
			err = ErrSandboxViolation
		}
		if err == nil {
			seen[fullPath] = true
			err = checkCatalogVersion(fullPath, tr.Path, tr.ExpectedVersion)
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", tr.Path, err))
			continue
		}
		valid = append(valid, tr)
	}
	result := &FixBatchResponse{TotalFound: len(req.Tracks), Errors: errs}
	if len(errs) != 0 || len(valid) == 0 {
		if len(valid) == 0 && len(errs) == 0 {
			result.Errors = []string{"no tracks selected"}
		}
		return result, nil
	}
	coverInfo, err := s.fetchCatalogCover(ctx, req.CoverURL)
	if err != nil {
		return nil, err
	}
	for _, tr := range valid {
		fullPath, err := s.musicSandbox.Resolve(tr.Path, false, sandbox.LiteralPath)
		if err == nil && filepath.Dir(fullPath) != fullDir {
			err = ErrSandboxViolation
		}
		if err == nil {
			_, err = s.mutateLibraryTags(ctx, fullPath, tr.Path, coverInfo, func(tags *id3.TrackTags) error {
				if tr.ExpectedVersion != tagVersion(tags) {
					return ErrAuditConflict
				}
				if tr.Title != "" { tags.Title = tr.Title }
				if tr.Artist != "" { tags.Artist = tr.Artist }
				if req.Album != "" { tags.Album = req.Album }
				if req.AlbumArtist != "" { tags.AlbumArtist = req.AlbumArtist }
				if tr.TrackNumber > 0 { tags.TrackNumber = tr.TrackNumber }
				if req.Year > 0 { tags.Year = req.Year }
				if req.Genre != "" { tags.Genre = id3.CanonicalizeGenre(req.Genre) }
				return nil
			})
		}
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", tr.Path, err))
		} else {
			result.FixedCount++
		}
	}
	if len(result.Errors) == 0 {
		if err := publishMissingCatalogCover(fullDir, coverInfo); err != nil {
			result.Errors = append(result.Errors, err.Error())
		}
	}
	result.Success = len(result.Errors) == 0
	return result, nil
}
