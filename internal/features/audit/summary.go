package audit

import (
	"context"
)

func (s *Service) GetSummary(ctx context.Context) (*AuditSummary, error) {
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
		if _, err := s.scanner.ScanAll(ctx); err != nil {
			return nil, err
		}
	}
	return s.GetSummary(ctx)
}

func (s *Service) Search(ctx context.Context, query string, limit int) (*SearchLibraryResult, error) {
	return s.repo.SearchLibrary(ctx, query, limit)
}
