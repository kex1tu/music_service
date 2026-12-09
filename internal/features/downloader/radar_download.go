package downloader

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"music-manager/internal/db"
	"music-manager/internal/services/resolver"
)

var (
	errRadarReleaseMissing   = errors.New("Релиз Радара не найден")
	errRadarDownloadConflict = errors.New("Конфликт загрузки релиза Радара")
)

// A full-release receipt is never satisfied by an unrelated backfill,
// redownload, partial selection, deleted, failed or cancelling job.
func validRadarQueueJob(job *Job) bool {
	if job == nil || job.IsBackfill || job.IsRedownload || job.CleanupPending != "" ||
		job.selectionCorrupt || job.SkipExisting || len(job.SelectedTrackIndices) != 0 {
		return false
	}
	switch job.Status {
	case StatusQueued, StatusWaitingSource, StatusResolving, StatusDownloading,
		StatusConverting, StatusTagging, StatusReady, StatusPartialReady:
		return true
	default:
		return false
	}
}

func sameRadarSource(left, right string) bool {
	key := soundCloudJobKey(left)
	return left == right || (key != "" && key == soundCloudJobKey(right))
}

// CreateRadarReleaseJob uses the durable release ID as its idempotency key.
// Queue creation, receipt and radar status are committed together.
func (s *Service) CreateRadarReleaseJob(ctx context.Context, releaseID int64, sourceURL string) (*Job, error) {
	if releaseID < 1 {
		return nil, errors.New("Некорректный ID релиза")
	}
	candidate, err := s.newQueuedJob(sourceURL, "auto", JobOptions{})
	if err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, errQueueStorage
	}
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	job, created, err := s.repo.createRadarJob(ctx, releaseID, candidate, func(job *Job) bool {
		if live := s.jobs[job.ID]; live != nil {
			return validRadarQueueJob(live.Snapshot())
		}
		return true
	})
	if err != nil {
		if errors.Is(err, errRadarReleaseMissing) || errors.Is(err, errRadarDownloadConflict) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", errQueueStorage, err)
	}
	if live := s.jobs[job.ID]; live != nil {
		return live, nil
	}
	s.registerJobLocked(job)
	if created || job.Status == StatusQueued {
		s.wakeWorker()
	}
	return job, nil
}

func (r *Repository) createRadarJob(ctx context.Context, releaseID int64, candidate *Job, liveValid func(*Job) bool) (*Job, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()

	// First statement reserves the SQLite writer. A concurrent caller cannot
	// read an absent receipt and then race this transaction to insert a job.
	inserted, err := tx.ExecContext(ctx, `
		INSERT INTO radar_download_receipts(release_id, job_id)
		SELECT id, ? FROM radar_releases WHERE id = ?
		ON CONFLICT(release_id) DO NOTHING`, candidate.ID, releaseID)
	if err != nil {
		return nil, false, err
	}
	n, err := inserted.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	var source, status string
	if err := tx.QueryRowContext(ctx, "SELECT source_url, status FROM radar_releases WHERE id = ?", releaseID).Scan(&source, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, errRadarReleaseMissing
		}
		return nil, false, err
	}
	if resolver.ExtractURLFromInput(source) != candidate.URL {
		return nil, false, fmt.Errorf("%w: источник изменился; обновите релиз", errRadarDownloadConflict)
	}
	switch status {
	case "new", "missing", "version_exists", "downloaded":
	default:
		return nil, false, fmt.Errorf("%w: релиз больше не доступен для загрузки", errRadarDownloadConflict)
	}

	var job *Job
	created := false
	if n == 0 {
		var previousID string
		if err := tx.QueryRowContext(ctx, "SELECT job_id FROM radar_download_receipts WHERE release_id = ?", releaseID).Scan(&previousID); err != nil {
			return nil, false, err
		}
		job, err = scanJob(tx.QueryRowContext(ctx, selectJobSQL+" WHERE j.id=?", previousID))
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (!validRadarQueueJob(job) || !liveValid(job))) {
			return nil, false, fmt.Errorf("%w: предыдущая задача отсутствует или завершилась ошибкой; проверьте раздел загрузок", errRadarDownloadConflict)
		}
		if err != nil {
			return nil, false, err
		}
	} else {
		// Adopt an existing full-release job if one was queued via another
		// interface before this release acquired a receipt.
		rows, err := tx.QueryContext(ctx, selectJobSQL+" WHERE j.url=? OR ?<>'' ORDER BY j.created_at,j.id", candidate.URL, soundCloudJobKey(candidate.URL))
		if err != nil {
			return nil, false, err
		}
		for rows.Next() {
			existing, err := scanJob(rows)
			if err != nil {
				rows.Close()
				return nil, false, err
			}
			if validRadarQueueJob(existing) && sameRadarSource(existing.URL, candidate.URL) && liveValid(existing) {
				job = existing
				break
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, false, err
		}
		if job == nil {
			if status == "downloaded" {
				return nil, false, fmt.Errorf("%w: релиз уже отмечен скачанным", errRadarDownloadConflict)
			}
			if err := writeJobSnapshot(ctx, tx, candidate.Snapshot(), insertJobSQL, true); err != nil {
				return nil, false, err
			}
			job = candidate
			created = true
		}
		if _, err := tx.ExecContext(ctx, "UPDATE radar_download_receipts SET job_id=? WHERE release_id=?", job.ID, releaseID); err != nil {
			return nil, false, err
		}
	}
	if status != "downloaded" {
		if err := db.UpdateRadarReleaseStatus(ctx, tx, releaseID, "downloaded"); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return job, created, nil
}
