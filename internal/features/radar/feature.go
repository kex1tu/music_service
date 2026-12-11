package radar

import (
	"github.com/go-chi/chi/v5"

	"music-manager/internal/core/auth"
)

// Module представляет изолированный вертикальный слайс Release Radar.
type Module struct {
	service *Service
}

// NewModule создает новый экземпляр Module.
func NewModule(svc *Service) *Module {
	return &Module{
		service: svc,
	}
}

// Name возвращает канонический идентификатор слайса.
func (m *Module) Name() string {
	return "radar"
}

// Service возвращает ссылку на доменный сервис радара.
func (m *Module) Service() *Service {
	return m.service
}

// RegisterRoutes регистрирует маршруты Release Radar в Chi-роутере.
func (m *Module) RegisterRoutes(r chi.Router) {
	r.Route("/api/radar", func(r chi.Router) {
		r.Get("/feed", m.GetFeed)
		r.Get("/unread-count", m.GetUnreadCount)
		r.Get("/artists", m.GetLibraryArtists)
		r.With(auth.RequireRole("admin")).Post("/artists/{name}/custom-links", m.UpdateCustomLinks)
		r.Get("/artists/{name}/discography", m.GetArtistDiscography)
		r.With(auth.RequireRole("admin")).Post("/scan", m.TriggerScan)
		r.Get("/progress", m.GetScanProgress)
		r.With(auth.RequireRole("admin")).Post("/cancel", m.CancelScan)
		r.Get("/releases/{id}", m.GetReleaseDetail)
		r.With(auth.RequireRole("admin")).Post("/releases/{id}/status", m.SetReleaseStatus)
	})
}
