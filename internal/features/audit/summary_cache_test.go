package audit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type summaryTestRepo struct {
	AuditRepository
	calls   atomic.Int32
	count   atomic.Int32
	fail    atomic.Bool
	started chan struct{}
	release chan struct{}
}

func (r *summaryTestRepo) GetAuditSummary(ctx context.Context) (*AuditSummary, error) {
	r.calls.Add(1)
	count := r.count.Load()
	if r.started != nil {
		select {
		case r.started <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		select {
		case <-r.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if r.fail.Load() {
		return nil, errors.New("summary fixture failure")
	}
	return &AuditSummary{TotalTracks: int(count)}, nil
}

func (r *summaryTestRepo) GetTracksForDuplicatesScan(context.Context) ([]TrackCandidateDTO, error) {
	return nil, nil
}

func (r *summaryTestRepo) GetTracksForTagAudit(context.Context) ([]TagAuditTrackDTO, error) {
	return nil, nil
}

func newSummaryTestService(t *testing.T, repo *summaryTestRepo) *Service {
	t.Helper()
	s := NewService(ServiceConfig{Repo: repo})
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func assertSummaryCount(t *testing.T, s *Service, count int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	got, err := s.GetSummary(ctx)
	if err != nil || got == nil || got.TotalTracks != count {
		t.Fatalf("summary=%+v err=%v, want %d", got, err, count)
	}
}

func expireSummary(s *Service, age time.Duration) {
	s.summaryMu.Lock()
	s.summaryAt = time.Now().Add(-age)
	s.summaryMu.Unlock()
}

func waitSummaryFlight(t *testing.T, s *Service) {
	t.Helper()
	s.summaryMu.Lock()
	flight := s.summaryFlight
	s.summaryMu.Unlock()
	if flight != nil {
		select {
		case <-flight.done:
		case <-time.After(5*time.Second):
			t.Fatal("summary refresh did not finish")
		}
	}
}

func TestSummaryCacheTTLAndRefresh(t *testing.T) {
	repo := &summaryTestRepo{}
	repo.count.Store(1)
	s := newSummaryTestService(t, repo)
	assertSummaryCount(t, s, 1)
	repo.count.Store(2)
	assertSummaryCount(t, s, 1)
	if repo.calls.Load() != 1 {
		t.Fatal("warm request recalculated")
	}
	expireSummary(s, summaryTTL + time.Second)
	assertSummaryCount(t, s, 1)
	waitSummaryFlight(t, s)
	assertSummaryCount(t, s, 2)
	if repo.calls.Load() != 2 {
		t.Fatal("expected one background refresh")
	}
	repo.count.Store(3)
	got, err := s.Refresh(t.Context())
	if err != nil || got == nil || got.TotalTracks != 3 {
		t.Fatalf("forced refresh=%+v err=%v", got, err)
	}
	assertSummaryCount(t, s, 3)
}

func TestSummaryCacheSingleFlightAndInvalidation(t *testing.T) {
	repo := &summaryTestRepo{started: make(chan struct{}, 10), release: make(chan struct{})}
	repo.count.Store(1)
	s := newSummaryTestService(t, repo)
	type response struct {
		value *AuditSummary
		err   error
	}
	results := make(chan response, 8)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for i := 0; i < cap(results); i++ {
		go func() {
			got, err := s.GetSummary(ctx)
			results <- response{got, err}
		}()
	}
	select {
	case <-repo.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := s.GetSummary(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled caller: %v", err)
	}
	repo.count.Store(2)
	s.InvalidateSummary()
	close(repo.release)
	for i := 0; i < cap(results); i++ {
		select {
		case got := <-results:
			if got.err != nil || got.value == nil || got.value.TotalTracks != 2 {
				t.Fatalf("obsolete summary escaped: %+v, %v", got.value, got.err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if repo.calls.Load() != 2 {
		t.Fatalf("want two serialized calculations, got %d", repo.calls.Load())
	}
}

func TestSummaryCacheFailedRefresh(t *testing.T) {
	repo := &summaryTestRepo{}
	repo.count.Store(4)
	s := newSummaryTestService(t, repo)
	assertSummaryCount(t, s, 4)
	repo.fail.Store(true)
	expireSummary(s, summaryTTL + time.Second)
	assertSummaryCount(t, s, 4)
	waitSummaryFlight(t, s)
	assertSummaryCount(t, s, 4)
	if repo.calls.Load() != 2 {
		t.Fatal("failed refresh retried before backoff")
	}
	expireSummary(s, summaryMaxAge + time.Second)
	if _, err := s.GetSummary(t.Context()); err == nil {
		t.Fatal("expired snapshot hid error")
	}
	repo.fail.Store(false)
	repo.count.Store(5)
	assertSummaryCount(t, s, 5)
}
