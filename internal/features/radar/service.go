package radar

import (
	"context"
	"fmt"

	"music-manager/internal/db"
	serviceRadar "music-manager/internal/services/radar"
)

// ScannerEngine определяет контракт фонового сканера и агрегатора релизов.
type ScannerEngine interface {
	ScanArtist(ctx context.Context, artistName string) (*serviceRadar.ScanArtistResult, error)
	ScanArtistByID(ctx context.Context, artistID int64) (*serviceRadar.ScanArtistResult, error)
	ScanAll(ctx context.Context, trigger string) error
	GetProgress() serviceRadar.ScanProgress
	CancelScan()
	UpdateArtistCustomLinks(ctx context.Context, artistName, alias, deezerID, mbID, yandexID string) error
}

// TracklistProvider resolves and validates a complete catalog tracklist on demand.
type TracklistProvider interface {
	GetReleaseTracklist(ctx context.Context, deezerID, title, artist string, expectedCount int) ([]db.CatalogTrack, error)
}

// ServiceConfig определяет зависимости для инициализации сервиса Radar.
type ServiceConfig struct {
	Repo       Repository
	Scanner    ScannerEngine
	Tracklists TracklistProvider
}

// Service инкапсулирует бизнес-логику Release Radar и поиска пробелов в дискографии.
type Service struct {
	repo       Repository
	scanner    ScannerEngine
	tracklists TracklistProvider
}

// NewService создает новый экземпляр Service.
func NewService(cfg ServiceConfig) *Service {
	return &Service{
		repo: cfg.Repo, scanner: cfg.Scanner, tracklists: cfg.Tracklists,
	}
}

// GetFeed возвращает ленту релизов Радара с фильтрами и пагинацией.
func (s *Service) GetFeed(ctx context.Context, relType, search string, limit, offset int) ([]RadarRelease, int, error) {
	if s.repo == nil {
		return []RadarRelease{}, 0, nil
	}
	return s.repo.GetRadarFeed(ctx, relType, search, limit, offset)
}

// GetFeedSnapshot returns one page and the version of its ordered membership.
func (s *Service) GetFeedSnapshot(ctx context.Context, relType, search string, limit, page int) ([]RadarRelease, int, string, error) {
	if s.repo == nil {
		return []RadarRelease{}, 0, "empty", nil
	}
	return s.repo.GetRadarFeedSnapshot(ctx, relType, search, limit, page)
}

// GetUnreadCount возвращает количество непросмотренных новинок Радара.
func (s *Service) GetUnreadCount(ctx context.Context) (int, error) {
	if s.repo == nil {
		return 0, nil
	}
	return s.repo.GetRadarUnreadCount(ctx)
}

// GetLibraryArtists возвращает список исполнителей медиатеки.
func (s *Service) GetLibraryArtists(ctx context.Context) ([]TrackedArtist, error) {
	if s.repo == nil {
		return []TrackedArtist{}, nil
	}
	return s.repo.GetLibraryArtists(ctx)
}

// UpdateCustomLinks обновляет пользовательские идентификаторы артиста в каталогах.
func (s *Service) UpdateCustomLinks(ctx context.Context, name, alias, deezerID, mbID, yandexID string, artistID int64) error {
	if artistID > 0 && s.repo != nil {
		return s.repo.SetArtistLinks(ctx, artistID, name, alias, deezerID, mbID, yandexID)
	}
	if s.scanner == nil {
		return fmt.Errorf("scanner engine unavailable")
	}
	return s.scanner.UpdateArtistCustomLinks(ctx, name, alias, deezerID, mbID, yandexID)
}

// GetArtistDiscography возвращает дискографию артиста с маркировкой статусов релизов.
func (s *Service) GetArtistDiscography(ctx context.Context, name string, artistID ...int64) ([]RadarRelease, *TrackedArtist, error) {
	if s.repo == nil {
		return []RadarRelease{}, nil, nil
	}
	releases, err := s.repo.GetArtistDiscography(ctx, name, artistID...)
	if err != nil {
		return nil, nil, err
	}
	if len(artistID) > 0 && artistID[0] > 0 {
		artists, err := s.repo.GetLibraryArtists(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, tracked := range artists {
			if tracked.ArtistID == artistID[0] {
				return releases, &tracked, nil
			}
		}
		return releases, nil, nil
	}
	tracked, _ := s.repo.GetTrackedArtistByName(ctx, name)
	return releases, tracked, nil
}

// ScanArtist запускает обнаружение новинок для одного конкретного артиста.
func (s *Service) ScanArtist(ctx context.Context, artistName string, artistID int64) (*serviceRadar.ScanArtistResult, error) {
	if s.scanner == nil {
		return nil, fmt.Errorf("scanner engine unavailable")
	}
	if artistID > 0 {
		return s.scanner.ScanArtistByID(ctx, artistID)
	}
	return s.scanner.ScanArtist(ctx, artistName)
}

// ScanAll запускает пакетное сканирование медиатеки.
func (s *Service) ScanAll(ctx context.Context, trigger string) error {
	if s.scanner == nil {
		return fmt.Errorf("scanner engine unavailable")
	}
	return s.scanner.ScanAll(ctx, trigger)
}

// GetProgress возвращает текущий статус фонового сканирования.
func (s *Service) GetProgress() serviceRadar.ScanProgress {
	if s.scanner == nil {
		return serviceRadar.ScanProgress{}
	}
	return s.scanner.GetProgress()
}

// CancelScan прерывает текущее сканирование.
func (s *Service) CancelScan() {
	if s.scanner != nil {
		s.scanner.CancelScan()
	}
}

// SetReleaseStatus изменяет статус релиза ('ignored', 'downloaded', 'new').
func (s *Service) SetReleaseStatus(ctx context.Context, releaseID int64, status string) error {
	if s.repo == nil {
		return fmt.Errorf("repository unavailable")
	}
	return s.repo.SetRadarReleaseStatus(ctx, releaseID, status)
}
