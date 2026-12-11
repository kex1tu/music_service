package tageditor

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"music-manager/internal/core/auth"
	"music-manager/internal/core/httputil"
)

// Module представляет изолированный вертикальный слайс TagEditor & Metadata.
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
	return "tageditor"
}

// Service возвращает ссылку на доменный сервис редактора тегов.
func (m *Module) Service() *Service {
	return m.service
}

func (m *Module) SetJobOwnerLookup(lookup auth.JobOwnerLookup) {
	m.jobOwners = lookup
}

func (m *Module) authorizePath(w http.ResponseWriter, r *http.Request, relPath string, write bool) bool {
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
		if write {
			httputil.RespondError(w, http.StatusForbidden, "regular users may only edit their own staging files")
			return false
		}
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

func normalizeStagingPath(value string) string {
	value = strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	value = strings.TrimPrefix(strings.TrimPrefix(value, "tmp_downloads/"), "tmp/")
	value = strings.TrimPrefix(value, "./")
	return strings.Trim(value, "/")
}

// RegisterRoutes регистрирует все 39 защищённых HTTP-маршрутов модуля в Chi-роутере.
func (m *Module) RegisterRoutes(r chi.Router) {
	// 1. Канонические маршруты /tags (15 эндпоинтов)
	r.Route("/tags", func(r chi.Router) {
		r.Get("/", m.GetTags)
		r.Post("/", m.SaveTags)
		r.Post("/batch", m.BatchSaveTags)
		r.With(auth.RequireRole("admin")).Post("/batch-edit", m.BatchEditTags)
		r.Put("/batch", m.BatchSaveTags)
		r.Post("/recognize-audio", m.RecognizeAudio)
		r.Get("/cover", m.GetCover)
		r.Get("/covers/search", m.SearchCovers)

		// Deezer алиасы
		r.Get("/search-deezer-albums", m.SearchDeezerAlbums)
		r.Get("/deezer/albums", m.SearchDeezerAlbums)
		r.Get("/deezer-album-details", m.GetDeezerAlbumDetails)
		r.Get("/deezer/albums/{id}", m.GetDeezerAlbumDetails)
		r.Get("/search-deezer-tracks", m.SearchDeezerTracks)
		r.Get("/deezer/tracks", m.SearchDeezerTracks)
		r.Get("/deezer-track-details", m.GetDeezerTrackDetails)
		r.Get("/deezer/tracks/{id}", m.GetDeezerTrackDetails)
	})

	// 2. Современные RESTful алиасы под префиксом /api/tags (12 эндпоинтов)
	r.Route("/api/tags", func(r chi.Router) {
		r.Get("/", m.GetTags)
		r.Post("/", m.SaveTags)
		r.Post("/batch", m.BatchSaveTags)
		r.With(auth.RequireRole("admin")).Post("/batch-edit", m.BatchEditTags)
		r.Put("/batch", m.BatchSaveTags)
		r.Post("/recognize-audio", m.RecognizeAudio)
		r.Get("/cover", m.GetCover)
		r.Get("/covers/search", m.SearchCovers)
		r.Get("/deezer/albums", m.SearchDeezerAlbums)
		r.Get("/deezer/albums/{id}", m.GetDeezerAlbumDetails)
		r.Get("/deezer/tracks", m.SearchDeezerTracks)
		r.Get("/deezer/tracks/{id}", m.GetDeezerTrackDetails)
		r.With(auth.RequireRole("admin")).Post("/rename-pattern", m.RenamePattern)
	})

	// 3. Единый API поиска по внешним каталогам /api/catalog (4 эндпоинта)
	r.Route("/api/catalog", func(r chi.Router) {
		r.Get("/search", m.SearchCatalog)
		r.Get("/deezer/album/{id}", m.GetCatalogDeezerAlbum)
		r.Get("/musicbrainz/release/{id}", m.GetCatalogMusicBrainzRelease)
		r.Get("/shazam/track/{id}", m.GetCatalogShazamTrack)
	})

	// 4. Защищённые маршруты MusicBrainz OAuth API /api/auth/musicbrainz (3 эндпоинта; публичный callback регистрируется в основном роутере)
	r.Route("/api/auth/musicbrainz", func(r chi.Router) {
		r.With(auth.RequireRole("admin")).Get("/login", m.MusicBrainzLogin)
		r.Get("/status", m.MusicBrainzStatus)
		r.With(auth.RequireRole("admin")).Post("/disconnect", m.MusicBrainzDisconnect)
	})

	// 5. Puddletag Workstation и переименование файлов по шаблону (5 эндпоинтов)
	r.With(auth.RequireRole("admin")).Post("/files/rename-pattern", m.RenamePattern)
	r.Route("/puddletag", func(r chi.Router) {
		r.With(auth.RequireRole("admin")).Post("/rename-pattern", m.RenamePattern)
		r.Post("/batch", m.BatchSaveTags)
	})
	r.Route("/api/puddletag", func(r chi.Router) {
		r.With(auth.RequireRole("admin")).Post("/rename-pattern", m.RenamePattern)
		r.Post("/batch", m.BatchSaveTags)
	})
}
