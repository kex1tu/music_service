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
	"music-manager/internal/db"
	"music-manager/internal/id3"
	"music-manager/internal/services/resolver"
)

type backfillEditorTrack struct {
	id3.TrackTags
	AudioIdentity string `json:"audio_identity"`
}

func backfillAudioIdentity(path string) string {
	identity, err := id3.AudioIdentity(path)
	if err != nil { return "" }
	return identity
}

func (s *Service) GetIncompleteAlbums(ctx context.Context) (*IncompleteAlbumsResponse, error) {
	return s.GetIncompleteAlbumsPage(ctx, 100, 0)
}

func (s *Service) GetIncompleteAlbumsPage(ctx context.Context, limit, offset int) (*IncompleteAlbumsResponse, error) {
	total, err := s.repo.CountIncompleteAlbums(ctx)
	if err != nil {
		return nil, err
	}
	dtos, err := s.repo.GetIncompleteAlbumsPage(ctx, limit, offset)
	if err != nil {
		return nil, err
	}

	var albums []IncompleteAlbum
	totalMissing := 0

	for _, a := range dtos {
		missing, err := s.repo.GetMissingTracksForAlbum(ctx, a.FolderPath)
		if err != nil {
			return nil, err
		}
		nums := make([]int, 0, len(missing))
		for _, track := range missing {
			nums = append(nums, track.TrackNumber)
		}

		totalMissing += len(nums)
		isCatMatched := a.Completeness != "unknown"
		albums = append(albums, IncompleteAlbum{
			Path:                a.FolderPath,
			Album:               a.Title,
			Artist:              a.Artist,
			Year:                a.Year,
			HasCover:            a.HasCover,
			CoverURL:            a.CoverPath,
			PresentCount:        a.PresentCount,
			ExpectedCount:       a.ExpectedCount,
			MissingTrackNumbers: nums,
			MissingTracks:       missing,
			IsCatalogMatched:    isCatMatched,
			Completeness:        a.Completeness,
			DeezerAlbumID:       a.DeezerAlbumID,
		})
	}

	return &IncompleteAlbumsResponse{
		Albums:                albums,
		TotalIncompleteAlbums: total,
		TotalMissingTracks:    totalMissing,
	}, nil
}


type scoredDeezerAlbum struct {
	album     resolver.DeezerAlbum
	score     float64
	countDiff int
}

func scoreCatalogAlbum(title, artist string, expectedCount int, candidate resolver.DeezerAlbum) (float64, bool) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(artist) == "" || candidate.ID <= 0 {
		return 0, false
	}
	evaluation := resolver.EvaluateTrack(title, artist, 0, candidate.Title, candidate.Artist.Name, 0)
	if !evaluation.Compatible || evaluation.TitleSimilarity < 0.80 || evaluation.ArtistSimilarity < 0.80 {
		return 0, false
	}
	score := evaluation.TitleSimilarity*60 + evaluation.ArtistSimilarity*40
	if expectedCount > 0 && candidate.NbTracks > 0 {
		diff := candidate.NbTracks - expectedCount
		if diff < 0 { diff = -diff }
		score -= min(float64(diff)*0.25, 5)
	}
	return score, true
}

// findDeezerAlbum chooses a release by both title and artist evidence, then
// accepts only a complete, internally consistent tracklist. Search order is
// never treated as proof of identity.
func (s *Service) findDeezerAlbum(ctx context.Context, title, artist, artistID, exactID string, expectedCount int) (*resolver.DeezerAlbum, []db.CatalogTrack, error) {
	if s.deezer == nil {
		return nil, nil, ErrAlbumNotFound
	}
	if exactID != "" {
		album, err := s.deezer.GetAlbum(ctx, exactID)
		if err != nil { return nil, nil, err }
		if album == nil || strconv.FormatInt(album.ID, 10) != exactID {
			return nil, nil, ErrAlbumNotFound
		}
		if artistID != "" && !album.MatchesArtistID(artistID) {
			return nil, nil, ErrAlbumNotFound
		}
		if _, ok := scoreCatalogAlbum(title, artist, expectedCount, *album); !ok {
			return nil, nil, ErrAlbumNotFound
		}
		tracks, err := resolver.DeezerCatalogTracks(album)
		if err != nil { return nil, nil, err }
		return album, tracks, nil
	}
	query := strings.TrimSpace(artist + " " + title)
	if query == "" { return nil, nil, ErrAlbumNotFound }
	results, err := s.deezer.SearchAlbums(ctx, query)
	if err != nil { return nil, nil, err }
	candidates := make([]scoredDeezerAlbum, 0, len(results))
	seen := make(map[int64]bool)
	for _, candidate := range results {
		if seen[candidate.ID] { continue }
		seen[candidate.ID] = true
		score, ok := scoreCatalogAlbum(title, artist, expectedCount, candidate)
		if !ok { continue }
		if artistID != "" && candidate.MatchesArtistID(artistID) { score += 2 }
		diff := 0
		if expectedCount > 0 && candidate.NbTracks > 0 {
			diff = candidate.NbTracks - expectedCount
			if diff < 0 { diff = -diff }
		}
		candidates = append(candidates, scoredDeezerAlbum{album: candidate, score: score, countDiff: diff})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score { return candidates[i].score > candidates[j].score }
		if candidates[i].countDiff != candidates[j].countDiff { return candidates[i].countDiff < candidates[j].countDiff }
		return candidates[i].album.ID < candidates[j].album.ID
	})
	for _, candidate := range candidates[:min(5, len(candidates))] {
		album, err := s.deezer.GetAlbum(ctx, strconv.FormatInt(candidate.album.ID, 10))
		if err != nil || album == nil || album.ID != candidate.album.ID { continue }
		if _, ok := scoreCatalogAlbum(title, artist, expectedCount, *album); !ok { continue }
		tracks, err := resolver.DeezerCatalogTracks(album)
		if err != nil { continue }
		return album, tracks, nil
	}
	return nil, nil, ErrAlbumNotFound
}

func (s *Service) CatalogMatchAlbum(ctx context.Context, albumPath, deezerID string) (map[string]any, error) {
	meta, err := s.repo.GetAlbumMetadataByPath(ctx, albumPath)
	if err != nil { meta = &IncompleteAlbumDTO{FolderPath: albumPath} }
	if deezerID == "" && meta.DeezerAlbumID != nil { deezerID = *meta.DeezerAlbumID }

	matchedAlbum, catalog, err := s.findDeezerAlbum(ctx, meta.Title, meta.Artist, meta.DeezerArtistID, deezerID, meta.ExpectedCount)
	if err != nil {
		if errors.Is(err, ErrAlbumNotFound) {
			return map[string]any{
				"path": albumPath, "album": filepath.Base(albumPath),
				"present_count": meta.PresentCount, "expected_count": 0,
				"missing_track_numbers": []int{}, "missing_tracks": []any{}, "all_tracks": []any{},
				"is_catalog_matched": false, "completeness": "unknown",
			}, nil
		}
		return nil, fmt.Errorf("поиск альбома в каталоге: %w", err)
	}

	cover := matchedAlbum.BestCoverURL()
	year := matchedAlbum.ReleaseYear()
	matched := make(map[db.TrackPosition]bool)
	if meta.ID > 0 {
		matched, err = s.repo.VerifyCatalog(ctx, meta.ID, strconv.FormatInt(matchedAlbum.ID, 10), catalog, meta.catalogRevision)
		if err != nil { return nil, err }
	}

	allTracks := make([]map[string]any, 0, len(catalog))
	missingTracks := make([]map[string]any, 0)
	missingNums := make([]int, 0)
	for _, track := range catalog {
		present := matched[track.TrackPosition]
		info := map[string]any{
			"track_number": track.TrackNumber, "disc_number": track.DiscNumber, "title": track.Title,
			"artist": track.Artist, "duration": track.Duration, "deezer_id": track.DeezerID,
			"deezer_url": track.DeezerURL, "is_present": present, "isrc": track.ISRC,
		}
		allTracks = append(allTracks, info)
		if !present { missingNums = append(missingNums, track.TrackNumber); missingTracks = append(missingTracks, info) }
	}
	presentCount, expectedCount := len(matched), len(catalog)
	completeness := "incomplete"
	if presentCount == expectedCount { completeness = "complete" }
	return map[string]any{
		"path": albumPath, "album": matchedAlbum.Title, "artist": matchedAlbum.Artist.Name, "year": year,
		"has_cover": cover != "", "cover_url": cover, "present_count": presentCount,
		"expected_count": expectedCount, "missing_track_numbers": missingNums,
		"missing_tracks": missingTracks, "all_tracks": allTracks, "is_catalog_matched": true,
		"completeness": completeness, "deezer_album_id": strconv.FormatInt(matchedAlbum.ID, 10),
	}, nil
}
func (s *Service) enrichCatalogArtists(ctx context.Context, catalog []db.CatalogTrack) {
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i := range catalog {
		if catalog[i].DeezerID == "" {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Go(func() {
			defer func() { <-sem }()
			trackCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			track, err := s.deezer.GetTrack(trackCtx, catalog[i].DeezerID)
			if err != nil || track == nil {
				return
			}
			var names []string
			for _, contributor := range track.Contributors {
				if contributor.Name != "" {
					names = append(names, contributor.Name)
				}
			}
			if len(names) > 0 {
				catalog[i].Artist = id3.FormatMultiValue(names)
			}
			if track.Artist.Name != "" {
				catalog[i].PrimaryArtist = track.Artist.Name
			}
			if track.Artist.ID > 0 {
				catalog[i].DeezerArtistID = strconv.FormatInt(track.Artist.ID, 10)
			}
			if track.ISRC != "" {
				catalog[i].ISRC = track.ISRC
			}
		})
	}
	wg.Wait()
}

func (s *Service) GetBackfillEditorData(ctx context.Context, albumPath, jobID string) (*BackfillEditorDataResponse, error) {
	var localTracks []backfillEditorTrack
	var backfillTracks []backfillEditorTrack

	if albumPath != "" && s.musicSandbox != nil {
		if _, err := s.musicSandbox.Resolve(albumPath, true, sandbox.LiteralPath); err != nil {
			albumPath = ""
		} else {
			albumPath = db.AlbumRoot(filepath.ToSlash(albumPath))
			root, err := s.musicSandbox.Resolve(albumPath, true, sandbox.LiteralPath)
			if err != nil {
				albumPath = ""
			} else if info, err := safefs.Stat(root); errors.Is(err, os.ErrNotExist) || (err == nil && !info.IsDir()) {
				// An absent local release is a valid editor state (staged
				// tracks may still be available). Never reinterpret its name.
				albumPath = ""
			} else if err != nil {
				return nil, err
			}
		}
	}
	if albumPath != "" && s.musicSandbox != nil {
		dirs := []string{albumPath}
		root, err := s.musicSandbox.Resolve(albumPath, true, sandbox.LiteralPath)
		if err != nil {
			return nil, err
		}
		entries, err := safefs.ReadDir(root)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() && db.DiscFolderNumber(entry.Name()) > 0 {
				dirs = append(dirs, filepath.Join(albumPath, entry.Name()))
			}
		}
		for _, dir := range dirs {
			full, err := s.musicSandbox.Resolve(dir, true, sandbox.LiteralPath)
			if err != nil {
				return nil, err
			}
			items, err := safefs.ReadDir(full)
			if err != nil {
				return nil, err
			}
			for _, entry := range items {
				if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".mp3") {
					continue
				}
				rel := filepath.Join(dir, entry.Name())
				item, err := s.musicSandbox.Resolve(rel, false, sandbox.LiteralPath)
				if err != nil {
					continue
				}
				if track, err := id3.ReadTags(item, rel); err == nil {
					track.DiscNumber = db.LocalDiscNumber(filepath.ToSlash(dir), track.DiscNumber)
					localTracks = append(localTracks, backfillEditorTrack{TrackTags: *track, AudioIdentity: backfillAudioIdentity(item)})
				}
			}
		}
	}

	canonicalArtist := ""
	canonicalAlbum := ""
	canonicalGenre := ""
	canonicalYear := 0

	for _, t := range localTracks {
		if canonicalArtist == "" {
			if t.AlbumArtist != "" {
				canonicalArtist = t.AlbumArtist
			} else if t.Artist != "" {
				canonicalArtist = t.Artist
			}
		}
		if canonicalAlbum == "" && t.Album != "" {
			canonicalAlbum = t.Album
		}
		if canonicalGenre == "" && t.Genre != "" {
			canonicalGenre = t.Genre
		}
		if canonicalYear == 0 && t.Year > 0 {
			canonicalYear = t.Year
		}
	}

	if jobID != "" && s.tmpSandbox != nil {
		jobDirRel := filepath.Join(jobID, "converted")
		if fullJobDir, err := s.tmpSandbox.Resolve(jobDirRel, false, sandbox.LiteralPath); err == nil {
			entries, _ := safefs.ReadDir(fullJobDir)
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".mp3") {
					itemRel := filepath.Join("tmp_downloads", jobID, "converted", e.Name())
					itemFull := filepath.Join(fullJobDir, e.Name())
					if t, err := id3.ReadTags(itemFull, itemRel); err == nil {
						backfillTracks = append(backfillTracks, backfillEditorTrack{TrackTags: *t, AudioIdentity: backfillAudioIdentity(itemFull)})
					}
				}
			}
		}
	}

	combined := append(localTracks, backfillTracks...)
	sort.SliceStable(combined, func(i, j int) bool {
		if combined[i].DiscNumber != combined[j].DiscNumber {
			return combined[i].DiscNumber < combined[j].DiscNumber
		}
		if combined[i].TrackNumber != combined[j].TrackNumber {
			return combined[i].TrackNumber < combined[j].TrackNumber
		}
		return combined[i].Title < combined[j].Title
	})

	var tracksAny []any
	for _, t := range combined {
		tracksAny = append(tracksAny, t)
	}

	var jobIDs []string
	if jobID != "" {
		jobIDs = append(jobIDs, jobID)
	}

	coverPath := ""
	hasCover := false

	if albumPath != "" && s.musicSandbox != nil {
		for _, name := range []string{"cover.jpg", "cover.png", "folder.jpg", "front.jpg"} {
			rel := filepath.Join(albumPath, name)
			if full, err := s.musicSandbox.Resolve(rel, true, sandbox.LiteralPath); err == nil {
				if _, err := safefs.Stat(full); err == nil {
					coverPath = rel
					hasCover = true
					break
				}
			}
		}
	}
	if !hasCover && jobID != "" && s.tmpSandbox != nil {
		rel := filepath.Join(jobID, "converted", "cover.jpg")
		if full, err := s.tmpSandbox.Resolve(rel, false, sandbox.LiteralPath); err == nil {
			if _, err := safefs.Stat(full); err == nil {
				coverPath = filepath.Join("tmp_downloads", jobID, "converted", "cover.jpg")
				hasCover = true
			}
		}
	}
	if !hasCover && jobID != "" && s.tmpSandbox != nil {
		rel := filepath.Join(jobID, "cover.jpg")
		if full, err := s.tmpSandbox.Resolve(rel, false, sandbox.LiteralPath); err == nil {
			if _, err := safefs.Stat(full); err == nil {
				coverPath = filepath.Join("tmp_downloads", jobID, "cover.jpg")
				hasCover = true
			}
		}
	}
	if !hasCover {
		for _, t := range combined {
			if t.HasCover {
				hasCover = true
				break
			}
		}
	}

	return &BackfillEditorDataResponse{
		Album: map[string]any{
			"album_artist": canonicalArtist,
			"album":        canonicalAlbum,
			"genre":        canonicalGenre,
			"year":         canonicalYear,
			"track_total":  len(combined),
		},
		Tracks:          tracksAny,
		SourceDir:       albumPath,
		CoverPath:       coverPath,
		HasCover:        hasCover,
		JobIDs:          jobIDs,
		MissingCount:    0,
		BackfilledCount: len(combined),
	}, nil
}

func (s *Service) DownloadMissing(ctx context.Context, req DownloadMissingRequest) ([]*BackfillJobInfo, error) {
	if s.backfillStarter == nil {
		return nil, errors.New("backfill starter is not configured")
	}

	if req.Path != "" {
		if s.musicSandbox != nil {
			full, err := s.musicSandbox.Resolve(req.Path, true, sandbox.LiteralPath)
			if err != nil {
				return nil, err
			}
			req.Path, err = s.musicSandbox.ToRelative(full)
			if err != nil {
				return nil, err
			}
		}
		req.Path = db.AlbumRoot(filepath.ToSlash(req.Path))
	}

	meta, _ := s.repo.GetAlbumMetadataByPath(ctx, req.Path)
	if req.Path == "" {
		return nil, ErrAuditConflict
	}
	{
		// All audit selections are accepted only from a freshly verified
		// official catalog and must still represent missing positions.
		if meta == nil || meta.DeezerAlbumID == nil || meta.Completeness != "incomplete" {
			return nil, ErrAuditConflict
		}
		if req.DeezerAlbumID == nil || *req.DeezerAlbumID != *meta.DeezerAlbumID {
			return nil, ErrAuditConflict
		}
		expectedAlbumID := *meta.DeezerAlbumID
		verified, err := s.CatalogMatchAlbum(ctx, req.Path, expectedAlbumID)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrAuditConflict, err)
		}
		if verified["is_catalog_matched"] != true || verified["completeness"] != "incomplete" || verified["deezer_album_id"] != expectedAlbumID {
			return nil, ErrAuditConflict
		}
		meta, err = s.repo.GetAlbumMetadataByPath(ctx, req.Path)
		if err != nil || meta == nil || meta.DeezerAlbumID == nil || *meta.DeezerAlbumID != expectedAlbumID || meta.Completeness != "incomplete" {
			return nil, ErrAuditConflict
		}
		gaps, err := s.repo.GetMissingTracksForAlbum(ctx, req.Path)
		if err != nil {
			return nil, err
		}
		missing := make(map[db.TrackPosition]db.BackfillSelection, len(gaps))
		for _, gap := range gaps {
			missing[gap.TrackPosition] = gap.BackfillSelection
		}
		// Translate legacy number/URL selections against the same freshly
		// verified gaps. Ambiguous numbers and unknown URLs fail closed.
		if len(req.Positions) == 0 {
			if len(req.TrackURLs) > 0 && len(req.TrackNumbers) > 0 {
				return nil, ErrAuditConflict
			}
			if len(req.TrackURLs) > 0 {
				for _, u := range req.TrackURLs {
					var candidates []db.BackfillSelection
					for _, gap := range missing {
						if gap.DeezerURL == u && u != "" {
							candidates = append(candidates, gap)
						}
					}
					if len(candidates) != 1 { return nil, ErrAuditConflict }
					req.Positions = append(req.Positions, candidates[0])
				}
			} else if len(req.TrackNumbers) > 0 {
				for _, n := range req.TrackNumbers {
					var candidates []db.BackfillSelection
					for _, gap := range missing {
						if gap.TrackNumber == n { candidates = append(candidates, gap) }
					}
					if len(candidates) != 1 { return nil, ErrAuditConflict }
					req.Positions = append(req.Positions, candidates[0])
				}
			} else {
				for _, gap := range gaps {
					req.Positions = append(req.Positions, gap.BackfillSelection)
				}
			}
		}
		if len(req.Positions) == 0 { return nil, ErrAuditConflict }
		seen := make(map[db.TrackPosition]bool)
		for i, position := range req.Positions {
			gap, ok := missing[position.TrackPosition]
			if !ok || seen[position.TrackPosition] || position.DeezerID == "" || position.DeezerID != gap.DeezerID {
				return nil, ErrAuditConflict
			}
			seen[position.TrackPosition] = true
			req.Positions[i] = gap
		}
		// Ignore caller-provided fallback URLs and numbers for explicit gaps.
		req.TrackURLs, req.TrackNumbers = nil, nil
		req.DeezerAlbumID = meta.DeezerAlbumID
	}
	albumTitle := ""
	artistName := ""
	deezerID := ""
	if meta != nil {
		albumTitle = meta.Title
		artistName = meta.Artist
		if meta.DeezerAlbumID != nil {
			deezerID = *meta.DeezerAlbumID
		}
	}
	if meta != nil && meta.Completeness == "complete" {
		return []*BackfillJobInfo{}, nil
	}
	if req.DeezerAlbumID != nil && *req.DeezerAlbumID != "" {
		deezerID = *req.DeezerAlbumID
	}
	if albumTitle == "" {
		albumTitle = filepath.Base(req.Path)
	}

	jobID, err := s.backfillStarter.CreateBackfillJob(
		ctx,
		req.Path,
		albumTitle,
		artistName,
		deezerID,
		req.TrackURLs,
		req.TrackNumbers,
		req.Positions...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to trigger backfill job: %w", err)
	}

	jobInfo := &BackfillJobInfo{
		ID:              jobID,
		Status:          "queued",
		IsBackfill:      true,
		TargetAlbumPath: &req.Path,
		AlbumTitle:      &albumTitle,
		ArtistName:      &artistName,
	}

	return []*BackfillJobInfo{jobInfo}, nil
}
