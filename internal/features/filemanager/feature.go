package filemanager

import (
	"github.com/go-chi/chi/v5"
)

// Module представляет изолированный вертикальный слайс FileManager & Streaming.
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
	return "filemanager"
}

// Service возвращает ссылку на доменный сервис файлового менеджера.
func (m *Module) Service() *Service {
	return m.service
}

// RegisterRoutes регистрирует маршруты файлового менеджера и стриминга в Chi-роутере.
func (m *Module) RegisterRoutes(r chi.Router) {
	// 1. Традиционные маршруты /files
	r.Route("/files", func(r chi.Router) {
		r.Get("/", m.ListFiles)
		r.Get("/directories", m.SearchDirectories)
		r.Delete("/", m.DeleteFile)
		r.Delete("/directory", m.DeleteDirectory)
		r.Post("/rename", m.RenameFile)
		r.Post("/reorganize", m.ReorganizeLibrary)
		r.Post("/redownload", m.Redownload)
		r.Post("/redownload/{jobID}/confirm", m.ConfirmRedownload)
	})

	// 2. Современные RESTful маршруты /api/files
	r.Route("/api/files", func(r chi.Router) {
		r.Get("/", m.ListFiles)
		r.Delete("/", m.DeleteFile)
		r.Delete("/directory", m.DeleteDirectory)
		r.Post("/rename", m.RenameFile)
		r.Post("/redownload", m.Redownload)
		r.Post("/redownload/{jobID}/confirm", m.ConfirmRedownload)
	})

	// Общий потоковый endpoint нужен React для предпрослушивания.
	r.Get("/api/stream", m.StreamAudio)
}
