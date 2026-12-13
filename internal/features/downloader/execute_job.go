package downloader

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"music-manager/internal/core/safefs"
	"music-manager/internal/services/resolver"
)

// executeJob запускает конвейер обработки задачи.
func (s *Service) executeJob(ctx context.Context, job *Job) {
	snap := job.Snapshot()
	if snap.manualTrackIndex != nil {
		s.executeManualTrack(ctx, job, snap)
	} else if job.IsBackfill {
		s.executeBackfill(ctx, job)
	} else {
		s.executeRegular(ctx, job)
	}
}

func (s *Service) executeRegular(ctx context.Context, job *Job) {
	snapshot := job.Snapshot()
	hasManual := snapshot.IsRedownload || hasManualSource(snapshot.Tracks)
	hasAutoRelease := slices.ContainsFunc(snapshot.Tracks, func(track resolver.ResolvedTrack) bool {
		return track.VersionStatus == resolver.AutoReleaseVersionStatus
	})
	frozen := len(snapshot.SelectedTrackIndices) > 0
	if frozen && len(snapshot.Tracks) == 0 {
		job.SetError(errPreflightExpired.Error())
		return
	}
	job.SetStatus(StatusResolving)
	job.UpdateProgress(5.0, "Определение источника и метаданных")

	if s.resolver == nil && !hasManual && !frozen {
		// Режим без внешнего резолвера (например, минимальные тесты)
		job.SetReady(job.CompletedTracks, job.TotalTracks)
		return
	}

	var meta *resolver.ReleaseMetadata
	var tracks []resolver.ResolvedTrack
	var err error
	if hasManual || hasAutoRelease || frozen {
		meta = &snapshot.AlbumMetadata
		tracks = snapshot.Tracks
	} else {
		meta, tracks, err = s.resolveURL(ctx, job.URL, job.Source)
	}
	if err != nil {
		job.SetError(fmt.Sprintf("Ошибка разрешения: %v", err))
		return
	}

	if meta == nil {
		meta = &resolver.ReleaseMetadata{}
	}

	if len(tracks) == 0 {
		job.SetError("Не выбрано ни одного трека для загрузки")
		return
	}
	if snapshot.SkipExisting && !hasManual && !hasAutoRelease && s.repo != nil {
		tracks, err = filterMissingTracks(ctx, tracks, s.repo.CheckTrackInLibrary)
		if err != nil {
			if ctx.Err() != nil {
				job.SetError("Загрузка отменена")
			} else {
				job.SetError(fmt.Sprintf("Ошибка проверки медиатеки: %v", err))
			}
			return
		}
		if len(tracks) == 0 {
			job.SetReady(0, 0)
			return
		}
	}

	step := "Метаданные получены, запуск загрузки"
	if !hasManual && !hasAutoRelease {
		job.UpdateProgress(8.0, "Поиск источника релиза")
		match, _ := s.resolver.BindAutomaticRelease(ctx, snapshot.URL, meta, tracks)
		if ctx.Err() != nil {
			job.SetError("Загрузка отменена")
			return
		}
		if match != nil {
			step = fmt.Sprintf("Источник релиза выбран автоматически (%d/%d)", match.MatchedCount, match.TotalCount)
		} else if len(tracks) == 1 {
			job.UpdateProgress(8.0, "Поиск источника трека")
			trackMatch, _ := s.resolver.BindAutomaticSingleTrack(ctx, snapshot.URL, meta, tracks)
			if trackMatch != nil {
				step = "Источник трека выбран автоматически"
			}
		}
	}
	job.SetMetadata(*meta, tracks)
	job.UpdateProgress(10.0, step)

	rawDir := ""
	convertedDir := ""
	if s.tmpSandbox != nil {
		var err error
		rawDir, err = s.tmpSandbox.Resolve(filepath.Join(job.ID, "raw"), true)
		if err != nil {
			job.SetError(fmt.Sprintf("Песочница: %v", err))
			return
		}
		convertedDir, err = s.tmpSandbox.Resolve(filepath.Join(job.ID, "converted"), true)
		if err != nil {
			job.SetError(fmt.Sprintf("Песочница: %v", err))
			return
		}
		_ = safefs.MkdirAll(rawDir, 0700)
		_ = safefs.MkdirAll(convertedDir, 0700)
	}

	s.processTracks(ctx, job, meta, tracks, rawDir, convertedDir)
}

// filterMissingTracks returns a complete, ordered selection or an error.
// A failed lookup must not allow a partially checked release to be downloaded.
func filterMissingTracks(ctx context.Context, tracks []resolver.ResolvedTrack, lookup func(context.Context, string, string, ...*string) (*ExistingTrackInfo, error)) ([]resolver.ResolvedTrack, error) {
	missing := make([]resolver.ResolvedTrack, 0, len(tracks))
	for _, track := range tracks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		existing, err := lookup(ctx, track.Title, track.Artist, track.ISRC)
		if err != nil {
			return nil, fmt.Errorf("%q — %q: %w", track.Artist, track.Title, err)
		}
		if existing == nil {
			missing = append(missing, track)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return missing, nil
}

func (s *Service) executeBackfill(ctx context.Context, job *Job) {
	job.SetStatus(StatusResolving)
	job.UpdateProgress(5.0, "Определение недостающих треков для дозагрузки")

	meta, tracks, err := s.resolveBackfill(ctx, job.Snapshot())
	if err != nil {
		job.SetError(err.Error())
		return
	}

	if meta == nil {
		meta = &resolver.ReleaseMetadata{}
	}
	if job.AlbumTitle != nil {
		meta.AlbumTitle = *job.AlbumTitle
	}
	if job.ArtistName != nil {
		meta.AlbumArtist = *job.ArtistName
	}

	if len(tracks) == 0 {
		job.SetError("Не удалось найти недостающие треки")
		return
	}

	job.SetMetadata(*meta, tracks)

	rawDir := ""
	convertedDir := ""
	if s.tmpSandbox != nil {
		var err error
		rawDir, err = s.tmpSandbox.Resolve(filepath.Join(job.ID, "raw"), true)
		if err != nil {
			job.SetError(fmt.Sprintf("Песочница: %v", err))
			return
		}
		convertedDir, err = s.tmpSandbox.Resolve(filepath.Join(job.ID, "converted"), true)
		if err != nil {
			job.SetError(fmt.Sprintf("Песочница: %v", err))
			return
		}
		_ = safefs.MkdirAll(rawDir, 0700)
		_ = safefs.MkdirAll(convertedDir, 0700)
	}

	s.processTracks(ctx, job, meta, tracks, rawDir, convertedDir)
}
