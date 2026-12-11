package filemanager

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/core/auth"
	"music-manager/internal/core/httputil"
)

// Module представляет изолированный вертикальный слайс FileManager & Streaming.
type Module struct {
	service   *Service
	jobOwners auth.JobOwnerLookup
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

func (m *Module) SetJobOwnerLookup(lookup auth.JobOwnerLookup) {
	m.jobOwners = lookup
}

func (m *Module) authorizeStagingRead(w http.ResponseWriter, r *http.Request, relPath string) bool {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httputil.RespondError(w, http.StatusUnauthorized, "authentication required")
		return false
	}
	if principal.Role == "admin" {
		return true
	}
	jobID, staging := auth.StagingJobID(relPath)
	if !staging {
		return true
	}
	if jobID == "" || m.jobOwners == nil {
		httputil.RespondError(w, http.StatusNotFound, "staging job not found")
		return false
	}
	ownerID, exists, err := m.jobOwners.GetJobOwner(r.Context(), jobID)
	if err != nil {
		httputil.RespondError(w, http.StatusInternalServerError, "failed to verify staging ownership")
		return false
	}
	if !exists || ownerID != principal.ID {
		httputil.RespondError(w, http.StatusNotFound, "staging job not found")
		return false
	}
	return true
}

// RegisterRoutes регистрирует маршруты файлового менеджера и стриминга в Chi-роутере.
func (m *Module) RegisterRoutes(r chi.Router) {
	// 1. Традиционные маршруты /files
	r.Route("/files", func(r chi.Router) {
		r.Get("/", m.ListFiles)
		r.Get("/directories", m.SearchDirectories)
		r.With(auth.RequireRole("admin")).Delete("/", m.DeleteFile)
		r.With(auth.RequireRole("admin")).Delete("/directory", m.DeleteDirectory)
		r.With(auth.RequireRole("admin")).Post("/rename", m.RenameFile)
		r.With(auth.RequireRole("admin")).Post("/reorganize", m.ReorganizeLibrary)
		r.With(auth.RequireRole("admin")).Post("/redownload", m.Redownload)
		r.With(auth.RequireRole("admin")).Post("/redownload/{jobID}/confirm", m.ConfirmRedownload)
	})

	// 2. Современные RESTful маршруты /api/files
	r.Route("/api/files", func(r chi.Router) {
		r.Get("/", m.ListFiles)
		r.With(auth.RequireRole("admin")).Delete("/", m.DeleteFile)
		r.With(auth.RequireRole("admin")).Delete("/directory", m.DeleteDirectory)
		r.With(auth.RequireRole("admin")).Post("/rename", m.RenameFile)
		r.With(auth.RequireRole("admin")).Post("/redownload", m.Redownload)
		r.With(auth.RequireRole("admin")).Post("/redownload/{jobID}/confirm", m.ConfirmRedownload)
	})

	// Общий потоковый endpoint нужен React для предпрослушивания.
	r.Get("/api/stream", m.StreamAudio)
}
