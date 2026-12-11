package filemanager

import (
	"context"
	"fmt"
)

// Redownload stages a fresh download while preserving the existing library files.
func (s *Service) Redownload(ctx context.Context, req RedownloadRequest) (*RedownloadResponse, error) {
	if s.redownloadQueue == nil {
		return nil, fmt.Errorf("очередь загрузчика недоступна")
	}
	return s.prepareRedownload(ctx, req, "")
}

func (s *Service) RedownloadForOwner(ctx context.Context, req RedownloadRequest, ownerID string) (*RedownloadResponse, error) {
	if s.redownloadQueue == nil {
		return nil, fmt.Errorf("очередь загрузчика недоступна")
	}
	if ownerID == "" {
		return nil, fmt.Errorf("владелец повторной загрузки не определён")
	}
	return s.prepareRedownload(ctx, req, ownerID)
}
