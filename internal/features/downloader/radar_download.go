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
	return s.CreateRadarReleaseJobForOwner(ctx, releaseID, sourceURL, "")
}

// CreateRadarReleaseJobForOwner assigns request-created Radar jobs to the
// authenticated account. The owner is never accepted from the request body.
func (s *Service) CreateRadarReleaseJobForOwner(ctx context.Context, releaseID int64, sourceURL, ownerID string) (*Job, error) {
	return s.createRadarReleaseJob(ctx, releaseID, sourceURL, "", ownerID)
}

// RetryRadarReleaseJob authorizes replacement of exactly the observed receipt.
// The previous receipt ID is a compare-and-swap token, not a new random key.
func (s *Service) RetryRadarReleaseJob(ctx context.Context, releaseID int64, sourceURL, previousJobID string) (*Job, error) {
	return s.RetryRadarReleaseJobForOwner(ctx, releaseID, sourceURL, previousJobID, "")
}

// RetryRadarReleaseJobForOwner keeps ownership tied to the authenticated
// administrator when a confirmed Radar retry creates a replacement job.
func (s *Service) RetryRadarReleaseJobForOwner(ctx context.Context, releaseID int64, sourceURL, previousJobID, ownerID string) (*Job, error) {
	if previousJobID == "" {
		return nil, errRadarDownloadConflict
	}
	return s.createRadarReleaseJob(ctx, releaseID, sourceURL, previousJobID, ownerID)
}

func activeFullRadarJob(job *Job) bool {
	return validRadarQueueJob(job) && job.Status != StatusReady && job.Status != StatusPartialReady
}

func matchingRadarSource(job, candidate *Job) bool {
	return job != nil && sameRadarSource(job.URL, candidate.URL) &&
		(job.Source == candidate.Source || job.Source == "auto" || candidate.Source == "auto")
}

func (s *Service) createRadarReleaseJob(ctx context.Context, releaseID int64, sourceURL, previousJobID, ownerID string) (*Job, error) {
	if releaseID < 1 {
		return nil, errors.New("Некорректный ID релиза")
	}
	candidate, err := s.newQueuedJob(sourceURL, "auto", JobOptions{OwnerUserID: ownerID})
	if err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, errQueueStorage
	}
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	job, created, err := s.repo.createRadarJob(ctx, releaseID, candidate, previousJobID, func(job *Job, activeOnly bool) bool {
		if live := s.jobs[job.ID]; live != nil {
			snap := live.Snapshot()
			return matchingRadarSource(snap, candidate) && validRadarQueueJob(snap) &&
				(!activeOnly || activeFullRadarJob(snap))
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

func (r *Repository) createRadarJob(ctx context.Context, releaseID int64, candidate *Job, previousJobID string, liveValid func(*Job, bool) bool) (*Job, bool, error) {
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
	replacing := false
	if n == 0 {
		var currentID, replacedID string
		if err := tx.QueryRowContext(ctx, "SELECT job_id, previous_job_id FROM radar_download_receipts WHERE release_id = ?", releaseID).Scan(&currentID, &replacedID); err != nil {
			return nil, false, err
		}
		job, err = scanJob(tx.QueryRowContext(ctx, selectJobSQL+" WHERE j.id=?", currentID))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, false, err
		}
		// An ordinary replay and a replay of the most recent confirmed retry
		// may only return the actual current valid job, never replace it.
		if previousJobID == "" || previousJobID == replacedID {
			if !validRadarQueueJob(job) || !matchingRadarSource(job, candidate) || !liveValid(job, false) {
				return nil, false, fmt.Errorf("%w: предыдущая задача отсутствует, недоступна или её источник изменился", errRadarDownloadConflict)
			}
		} else {
			if previousJobID != currentID {
				return nil, false, fmt.Errorf("%w: квитанция изменилась; обновите релиз", errRadarDownloadConflict)
			}
			// A confirmed retry cannot create a competing active job, even
			// if the previous source changed. Cancel that job first.
			if job != nil && (activeFullRadarJob(job) || job.CleanupPending != "") {
				return nil, false, fmt.Errorf("%w: предыдущая задача ещё активна или очищается", errRadarDownloadConflict)
			}
			job = nil
			replacing = true
		}
	} else if previousJobID != "" {
		return nil, false, fmt.Errorf("%w: квитанция больше не существует", errRadarDownloadConflict)
	}
	if n != 0 || replacing {
		// Initial requests adopt an eligible ordinary job; confirmed retries
		// only adopt an active full job, not an already completed attempt.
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
			if validRadarQueueJob(existing) && (!replacing || activeFullRadarJob(existing)) &&
				matchingRadarSource(existing, candidate) && liveValid(existing, replacing) {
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
			if status == "downloaded" && !replacing {
				return nil, false, fmt.Errorf("%w: релиз уже отмечен скачанным", errRadarDownloadConflict)
			}
			if err := writeJobSnapshot(ctx, tx, candidate.Snapshot(), insertJobSQL, true); err != nil {
				return nil, false, err
			}
			job = candidate
			created = true
		}
		if replacing {
			// A historical job may have been manually retried in the queue.
			// Do not cycle the receipt token back to an older generation.
			var historical bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM radar_download_receipt_history WHERE release_id=? AND job_id=?)", releaseID, job.ID).Scan(&historical); err != nil {
				return nil, false, err
			}
			if historical {
				return nil, false, fmt.Errorf("%w: прежняя задача уже повторно запущена; проверьте очередь", errRadarDownloadConflict)
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO radar_download_receipt_history(release_id, job_id) VALUES(?, ?) ON CONFLICT DO NOTHING", releaseID, previousJobID); err != nil {
				return nil, false, err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE radar_download_receipts SET job_id=?, previous_job_id=? WHERE release_id=?", job.ID, previousJobID, releaseID); err != nil {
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

// createOrdinaryJobs respects active full radar jobs while preserving ordinary
// download behavior once a job is terminal. Reserve SQLite's writer before
// checking receipts, so the two directions cannot race across transactions.
func (r *Repository) createOrdinaryJobs(ctx context.Context, candidates []*Job, liveValid func(*Job, *Job) bool) ([]*Job, []*Job, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE radar_download_receipts SET job_id=job_id WHERE 0"); err != nil {
		return nil, nil, err
	}
	resolved := make([]*Job, 0, len(candidates))
	created := make([]*Job, 0, len(candidates))
	for _, candidate := range candidates {
		var match *Job
		if activeFullRadarJob(candidate) {
			rows, err := tx.QueryContext(ctx, selectJobSQL+` WHERE j.url=? AND j.id IN (
				SELECT job_id FROM radar_download_receipts UNION SELECT job_id FROM radar_download_receipt_history
			) ORDER BY j.created_at,j.id`, candidate.URL)
			if err != nil {
				return nil, nil, err
			}
			for rows.Next() {
				job, err := scanJob(rows)
				if err != nil {
					rows.Close()
					return nil, nil, err
				}
				if activeFullRadarJob(job) && matchingRadarSource(job, candidate) {
					if !liveValid(job, candidate) {
						rows.Close()
						return nil, nil, fmt.Errorf("%w: состояние задачи изменилось; повторите запрос", errRadarDownloadConflict)
					}
					match = job
					break
				}
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return nil, nil, err
			}
		}
		if match == nil {
			if err := writeJobSnapshot(ctx, tx, candidate.Snapshot(), insertJobSQL, true); err != nil {
				return nil, nil, err
			}
			match = candidate
			created = append(created, candidate)
		}
		resolved = append(resolved, match)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return resolved, created, nil
}
