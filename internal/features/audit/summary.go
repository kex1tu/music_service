package audit

import (
	"context"
	"time"
)

const (
	summaryTTL        = 60 * time.Second
	summaryMaxAge     = 2 * summaryTTL
	summaryRetryDelay = 5 * time.Second
)

type summaryFlight struct {
	done        chan struct{}
	invalidated bool
	err         error
}

// GetSummary serves a recent snapshot immediately. An expired snapshot can be
// served while one service-owned worker refreshes it, up to summaryMaxAge.
func (s *Service) GetSummary(ctx context.Context) (*AuditSummary, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.summaryMu.Lock()
		if err := s.ctx.Err(); err != nil {
			s.summaryMu.Unlock()
			return nil, err
		}
		now := time.Now()
		age := now.Sub(s.summaryAt)
		if s.summaryCached != nil && age < summaryTTL {
			result := *s.summaryCached
			s.summaryMu.Unlock()
			return &result, nil
		}
		stale := s.summaryCached != nil && age < summaryMaxAge
		if s.summaryFlight == nil && (!stale || !now.Before(s.summaryRetryAt)) {
			s.startSummaryLocked()
		}
		if stale {
			result := *s.summaryCached
			s.summaryMu.Unlock()
			return &result, nil
		}
		flight := s.summaryFlight
		s.summaryMu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		case <-flight.done:
			s.summaryMu.Lock()
			invalidated, err := flight.invalidated, flight.err
			s.summaryMu.Unlock()
			if !invalidated && err != nil {
				return nil, err
			}
			// A mutation may have invalidated this calculation. Recheck
			// under the mutex instead of returning its obsolete result.
		}
	}
}

// startSummaryLocked must be called with summaryMu held. Close cancels the
// service under the same mutex before waiting, so no new worker can race Wait.
func (s *Service) startSummaryLocked() {
	flight := &summaryFlight{done: make(chan struct{})}
	s.summaryFlight = flight
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		result, err := s.computeSummary(s.ctx)
		s.summaryMu.Lock()
		defer s.summaryMu.Unlock()
		flight.err = err
		if !flight.invalidated {
			if err == nil {
				s.summaryCached = result
				s.summaryAt = time.Now()
				s.summaryRetryAt = time.Time{}
			} else {
				s.summaryRetryAt = time.Now().Add(summaryRetryDelay)
			}
		}
		s.summaryFlight = nil
		close(flight.done)
	}()
}

// InvalidateSummary drops the snapshot and prevents an in-flight computation
// from publishing pre-mutation data. It does not start a second worker.
func (s *Service) InvalidateSummary() {
	s.summaryMu.Lock()
	defer s.summaryMu.Unlock()
	s.summaryCached = nil
	s.summaryRetryAt = time.Time{}
	if s.summaryFlight != nil {
		s.summaryFlight.invalidated = true
	}
}

func (s *Service) computeSummary(ctx context.Context) (*AuditSummary, error) {
	summary, err := s.repo.GetAuditSummary(ctx)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		summary = &AuditSummary{}
	}
	duplicates, err := s.GetDuplicates(ctx)
	if err != nil {
		return nil, err
	}
	summary.DuplicatesCount = duplicates.TotalDuplicateFiles

	// Use the same live classification as the tag-issues list, without
	// probing audio or materializing visible proposals for the summary.
	tagIssues, err := s.collectTagIssues(ctx, "all", 0, false)
	if err != nil {
		return nil, err
	}
	summary.TagIssuesCount = tagIssues.TotalCount

	return summary, nil
}

func (s *Service) Refresh(ctx context.Context) (*AuditSummary, error) {
	if s.scanner != nil {
		_, err := s.scanner.ScanAll(ctx)
		if err != nil {
			s.InvalidateSummary()
			return nil, err
		}
	}
	s.InvalidateSummary()
	return s.GetSummary(ctx)
}

func (s *Service) Search(ctx context.Context, query string, limit int) (*SearchLibraryResult, error) {
	return s.repo.SearchLibrary(ctx, query, limit)
}
