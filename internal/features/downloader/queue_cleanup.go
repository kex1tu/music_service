package downloader

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"strings"

	"music-manager/internal/core/safefs"
	"music-manager/internal/core/sandbox"
	"music-manager/internal/id3"
)

// Durable internal statuses use the existing status column. Clients see ERROR
// with cleanup_pending and an actionable message, using the existing queue UI.
const (
	cleanupDelete JobStatus = "CLEANUP_DELETE"
	cleanupRetry  JobStatus = "CLEANUP_RETRY"
)

var errCleanupPending = errors.New("очистка временных файлов не завершена; сервер повторит её автоматически")

// All cleanup transitions are serialized with claims and debounced writes by jobsMu.
// Write the intent before touching files, including for memory-only compatibility jobs.
func (s *Service) beginCleanupLocked(ctx context.Context, job *Job, action JobStatus) error {
	draft := job.Snapshot()
	previous := draft.Status
	draft.CleanupPending = action
	draft.Status = StatusError
	message := errCleanupPending.Error()
	draft.Error, draft.CurrentStep = &message, message
	if s.repo != nil {
		var err error
		if action == cleanupRetry && draft.IsBackfill {
			err = s.repo.updateJobWithSelection(ctx, draft, previous)
		} else {
			err = s.repo.UpdateJobStatus(ctx, job.ID, action, message, &message)
		}
		if errors.Is(err, ErrJobNotFound) {
			err = s.repo.CreateJob(ctx, draft)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errQueueStorage, err)
		}
	}
	job.applyQueueSnapshot(draft)
	if s.jobs[job.ID] != job {
		s.registerJobLocked(job)
	}
	job.Cancel()
	return nil
}

func (s *Service) completeCleanupLocked(ctx context.Context, job *Job) error {
	draft := job.Snapshot()
	if draft.CleanupPending != cleanupDelete && draft.CleanupPending != cleanupRetry {
		return errors.New("unknown cleanup action")
	}
	if draft.CleanupPending == cleanupRetry && draft.selectionCorrupt {
		return ErrCorruptJobSelection
	}
	if s.runningJobs[job.ID] {
		return errCleanupPending
	}
	if s.tmpSandbox == nil {
		return fmt.Errorf("%w: staging sandbox not configured", errCleanupPending)
	}
	dir, err := s.tmpSandbox.Resolve(job.ID, false)
	if err == nil {
		err = safefs.RemoveAll(dir)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errCleanupPending, err)
	}
	switch draft.CleanupPending {
	case cleanupDelete:
		// Keep the durable intent until both filesystem and database work succeed.
		return s.deleteJobLocked(ctx, job.ID, false)
	case cleanupRetry:
		draft.CleanupPending = ""
		draft.resetForQueue("Задача перезапущена, ожидает очереди")
		if s.repo != nil {
			if err := s.repo.updateJobWithSelection(ctx, draft, cleanupRetry); err != nil {
				return fmt.Errorf("%w: %w", errQueueStorage, err)
			}
		}
		job.applyQueueSnapshot(draft)
		s.wakeWorker()
		return nil
	default:
		return errors.New("unknown cleanup action")
	}
}

func (s *Service) retryPendingCleanups(ctx context.Context) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	for _, job := range s.jobs {
		if job.Snapshot().CleanupPending != "" {
			if err := s.completeCleanupLocked(ctx, job); err != nil {
				log.Printf("[Downloader] cleanup %s: %v", job.ID, err)
			}
		}
	}
}

func (s *Service) finishJobExecution(ctx context.Context, job *Job) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	delete(s.runningJobs, job.ID)
	if job.Snapshot().CleanupPending != "" {
		if err := s.completeCleanupLocked(ctx, job); err != nil {
			log.Printf("[Downloader] cleanup after worker %s: %v", job.ID, err)
		}
	}
}

// Older workers transcoded directly into converted. Only disregard a leftover
// there when it belongs to an explicitly failed track that never published it
// and has no library tags. A tagged file may have survived a crash before the
// next queue snapshot, so preserve it for import.
func (s *Service) unpublishedLegacyMP3s(job *Job) ([]string, error) {
	published := make(map[string]bool)
	for _, track := range job.Tracks {
		if track.ConvertedPath != nil {
			path := strings.TrimPrefix(strings.TrimPrefix(*track.ConvertedPath, "tmp_downloads/"), "tmp/")
			published[path] = true
		}
	}
	var unpublished []string
	for i, track := range job.Tracks {
		if track.Status != "error" || track.ConvertedPath != nil {
			continue
		}
		rel := filepath.Join(job.ID, "converted", convertedTrackFilename(track, i+1, job.IsBackfill, job.IsRedownload))
		if published[rel] {
			continue
		}
		path, err := s.tmpSandbox.Resolve(rel, false, sandbox.LiteralPath)
		if err != nil {
			return nil, err
		}
		info, err := safefs.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		frames, err := id3.ReadRawFrames(path)
		if err != nil {
			return nil, err
		}
		// FFmpeg drops input metadata, but may write its own encoder frame.
		hasLibraryTags := false
		for _, frame := range frames {
			if frame.ID != "TSSE" {
				hasLibraryTags = true
				break
			}
		}
		if !hasLibraryTags {
			unpublished = append(unpublished, path)
		}
	}
	return unpublished, nil
}
