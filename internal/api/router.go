package api

import (
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"music-manager/internal/api/handlers"
	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	featureAudit "music-manager/internal/features/audit"
	"music-manager/internal/features/downloader"
	featureFileManager "music-manager/internal/features/filemanager"
	featureRadar "music-manager/internal/features/radar"
	featureTagEditor "music-manager/internal/features/tageditor"
	"music-manager/web"
)

type RouterParams struct {
	Config            *config.Config
	AuthHandler       *handlers.AuthHandler
	Users             auth.UserLookup
	DownloaderModule  *downloader.Module
	AuditModule       *featureAudit.Module
	TagEditorModule   *featureTagEditor.Module
	FileManagerModule *featureFileManager.Module
	RadarModule       *featureRadar.Module
	TagHandler        *handlers.TagHandler
	FileHandler       *handlers.FileHandler
	LyricsHandler     *handlers.LyricsHandler
	RadarHandler      *handlers.RadarHandler
}

// NewRouter constructs and configures the main Chi HTTP router.
func NewRouter(p RouterParams) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))

	appAssets := web.AppAssets()
	var app http.Handler
	if appAssets != nil {
		app = appHandler(appAssets)
	}
	// /downloads is both the React page and the existing JSON queue endpoint.
	// /downloads is both the React page and the existing JSON queue endpoint.
	// Browser document requests negotiate HTML; fetch/API requests keep JSON.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				if r.URL.Path == "/downloads" || r.URL.Path == "/downloads/" {
					w.Header().Add("Vary", "Accept")
					if app != nil && isDownloadsDocumentRequest(r) {
						app.ServeHTTP(w, r)
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	})

	// Health check endpoint
	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","app":"music-manager","version":"1.0.0"}`))
	}
	r.Get("/api/health", healthHandler)
	r.Head("/api/health", healthHandler)

	rootHandler := func(w http.ResponseWriter, r *http.Request) {
		if target := r.URL.Query().Get("tagEditorJob"); target != "" {
			if target == "all" {
				http.Redirect(w, r, "/library/staging?all=1", http.StatusSeeOther)
			} else {
				http.Redirect(w, r, "/library/staging?job="+url.QueryEscape(target), http.StatusSeeOther)
			}
			return
		}
		// Existing MusicBrainz redirect URIs may still point to the root callback.
		if r.URL.Query().Get("code") != "" {
			if p.TagEditorModule != nil {
				p.TagEditorModule.MusicBrainzCallback(w, r)
				return
			}
			if p.TagHandler != nil {
				p.TagHandler.MusicBrainzCallback(w, r)
				return
			}
		}
		if app == nil {
			http.NotFound(w, r)
			return
		}
		app.ServeHTTP(w, r)
	}
	r.Get("/", rootHandler)
	r.Head("/", rootHandler)

	// Keep the former React mount as a compatibility alias. The application
	// detects this basename at startup; Vite assets themselves live at /assets.
	if app != nil {
		r.Get("/assets/*", app.ServeHTTP)
		r.Head("/assets/*", app.ServeHTTP)
		appRedirect := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			target := "/app/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusPermanentRedirect)
		})
		r.Get("/app", appRedirect.ServeHTTP)
		r.Head("/app", appRedirect.ServeHTTP)
		r.Get("/app/", app.ServeHTTP)
		r.Head("/app/", app.ServeHTTP)
		r.Get("/app/*", app.ServeHTTP)
		r.Head("/app/*", app.ServeHTTP)
	}

	// Public Auth Endpoints & Aliases
	r.Post("/login", p.AuthHandler.Login)
	r.Post("/logout", p.AuthHandler.Logout)
	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/login", p.AuthHandler.Login)
		r.Post("/register", p.AuthHandler.Register)
		r.Post("/logout", p.AuthHandler.Logout)
		r.Get("/me", p.AuthHandler.Me)
	})

	// Protected endpoints resolve the signed user ID against SQLite on every request.
	var authMiddleware func(http.Handler) http.Handler
	policy := auth.Policy{Name: p.Config.SessionCookieName, TTL: p.Config.SessionTTL, Secure: p.Config.SessionCookieSecure}
	if p.Users != nil {
		authMiddleware = auth.DatabaseMiddleware(p.Config.SecretKey, p.Users, policy)
	} else {
		// Compatibility for isolated router tests; production always supplies the account repository.
		authMiddleware = auth.Middleware(p.Config.SecretKey, policy)
	}

	// MusicBrainz OAuth Endpoints
	if p.TagEditorModule != nil {
		r.Get("/api/auth/musicbrainz/callback", p.TagEditorModule.MusicBrainzCallback)
	} else if p.TagHandler != nil {
		r.Route("/api/auth/musicbrainz", func(r chi.Router) {
			// Публичный callback для редиректа от musicbrainz.org
			r.Get("/callback", p.TagHandler.MusicBrainzCallback)

			// Защищенные эндпоинты (требуют сессии администратора)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware)
				r.With(auth.RequireRole("admin")).Get("/login", p.TagHandler.MusicBrainzLogin)
				r.Get("/status", p.TagHandler.MusicBrainzStatus)
				r.With(auth.RequireRole("admin")).Post("/disconnect", p.TagHandler.MusicBrainzDisconnect)
			})
		})
	}

	// Downloads API - Downloader Vertical Slice
	if p.DownloaderModule != nil {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			p.DownloaderModule.RegisterRoutes(r)
		})
	}

	// TagEditor API - TagEditor Vertical Slice
	if p.TagEditorModule != nil {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			p.TagEditorModule.RegisterRoutes(r)
		})
	} else if p.TagHandler != nil {
		// Tags API
		r.Route("/tags", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/", p.TagHandler.GetTags)
			r.Post("/recognize-audio", p.TagHandler.RecognizeAudio)
			r.Get("/cover", p.TagHandler.GetCover)
			r.Get("/covers/search", p.TagHandler.SearchCovers)
			r.Get("/search-deezer-albums", p.TagHandler.SearchDeezerAlbums)
			r.Get("/deezer/albums", p.TagHandler.SearchDeezerAlbums)
			r.Get("/deezer-album-details", p.TagHandler.GetDeezerAlbumDetails)
			r.Get("/deezer/albums/{id}", p.TagHandler.GetDeezerAlbumDetails)
			r.Get("/search-deezer-tracks", p.TagHandler.SearchDeezerTracks)
			r.Get("/deezer/tracks", p.TagHandler.SearchDeezerTracks)
			r.Get("/deezer-track-details", p.TagHandler.GetDeezerTrackDetails)
			r.Get("/deezer/tracks/{id}", p.TagHandler.GetDeezerTrackDetails)
		})

		// Unified Catalog API (Multi-Source Tag Search: Deezer, MusicBrainz, Shazam)
		r.Route("/api/catalog", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/search", p.TagHandler.SearchCatalog)
			r.Get("/deezer/album/{id}", p.TagHandler.GetCatalogDeezerAlbum)
			r.Get("/musicbrainz/release/{id}", p.TagHandler.GetCatalogMusicBrainzRelease)
			r.Get("/shazam/track/{id}", p.TagHandler.GetCatalogShazamTrack)
		})
	}

	// Lyrics API
	r.Route("/lyrics", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Get("/", p.LyricsHandler.GetLyrics)
		r.Get("/search", p.LyricsHandler.SearchLyrics)
		r.With(auth.RequireRole("admin")).Post("/", p.LyricsHandler.SaveLyrics)
		r.With(auth.RequireRole("admin")).Delete("/", p.LyricsHandler.DeleteLyrics)
	})

	// FileManager API - FileManager & Streaming Vertical Slice
	if p.FileManagerModule != nil {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			p.FileManagerModule.RegisterRoutes(r)
		})
	} else if p.FileHandler != nil {
		// Files API & Library Audit
		r.Route("/files", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/", p.FileHandler.ListFiles)
			r.With(auth.RequireRole("admin")).Delete("/", p.FileHandler.DeleteFile)
			if p.TagEditorModule == nil {
				r.With(auth.RequireRole("admin")).Post("/rename-pattern", p.FileHandler.RenamePattern)
			}

			if p.AuditModule == nil {
				r.Route("/audit", func(r chi.Router) {
					r.Get("/summary", p.FileHandler.AuditSummary)
					r.With(auth.RequireRole("admin")).Post("/refresh", p.FileHandler.RefreshAudit)
					r.Get("/invalid-paths", p.FileHandler.InvalidPaths)
					r.With(auth.RequireRole("admin")).Post("/fix-path", p.FileHandler.FixPath)
					r.With(auth.RequireRole("admin")).Post("/fix-all-paths", p.FileHandler.FixAllPaths)
					r.Get("/missing-lyrics", p.FileHandler.MissingLyrics)
					r.With(auth.RequireRole("admin")).Post("/missing-lyrics/fetch-all", p.FileHandler.BatchLyricsFetch)
					r.Get("/missing-lyrics/progress", p.FileHandler.BatchLyricsProgress)
					r.Get("/missing-covers", p.FileHandler.MissingCovers)
					r.With(auth.RequireRole("admin")).Post("/missing-covers/backfill", p.FileHandler.BackfillAlbumCover)
					r.With(auth.RequireRole("admin")).Post("/missing-covers/backfill-all", p.FileHandler.BatchCoversBackfill)
					r.Get("/missing-covers/progress", p.FileHandler.BatchCoversProgress)
					r.With(auth.RequireRole("admin")).Post("/missing-covers/cancel", p.FileHandler.CancelCoversBatch)
					r.With(auth.RequireRole("admin")).Post("/normalize-navidrome", p.FileHandler.NormalizeNavidrome)
					r.Get("/duplicates", p.FileHandler.Duplicates)
					r.With(auth.RequireRole("admin")).Post("/duplicates/fix", p.FileHandler.FixDuplicates)
					r.With(auth.RequireRole("admin")).Post("/duplicates/fix-all", p.FileHandler.FixAllDuplicates)
					r.Get("/non-en-genres", p.FileHandler.NonEnGenres)
					r.With(auth.RequireRole("admin")).Post("/retag-genres", p.FileHandler.RetagGenres)
					r.With(auth.RequireRole("admin")).Post("/reorganize", p.FileHandler.ReorganizeLibrary)
					r.Get("/incomplete-albums", p.FileHandler.IncompleteAlbums)
					r.Get("/incomplete-albums/catalog-match", p.FileHandler.CatalogMatch)
					r.Get("/incomplete-albums/editor-data", p.FileHandler.BackfillEditorData)
					r.Get("/incomplete-albums/backfill-editor-data", p.FileHandler.BackfillEditorData)
					r.With(auth.RequireRole("admin")).Post("/incomplete-albums/download-missing", p.FileHandler.DownloadMissing)
					r.Get("/tag-issues", p.FileHandler.TagIssues)
					r.With(auth.RequireRole("admin")).Post("/tag-issues/fix", p.FileHandler.FixTagIssue)
					r.With(auth.RequireRole("admin")).Post("/tag-issues/fix-safe", p.FileHandler.FixSafeTagIssues)
					r.With(auth.RequireRole("admin")).Post("/tag-issues/fix-selected", p.FileHandler.FixSelectedTagIssues)
					r.With(auth.RequireRole("admin")).Post("/tag-issues/fix-all", p.FileHandler.FixAllTagIssues)
					r.Get("/tag-issues/catalog-match", p.FileHandler.CatalogMatchTrack)
					r.Get("/tag-issues/catalog-match-album", p.FileHandler.CatalogMatchAlbum)
					r.With(auth.RequireRole("admin")).Post("/tag-issues/apply-catalog", p.FileHandler.ApplyCatalogTags)
					r.With(auth.RequireRole("admin")).Post("/tag-issues/apply-catalog-album", p.FileHandler.ApplyCatalogAlbum)
				})
			}
		})

		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/api/stream", p.FileHandler.StreamAudio)
		})
	}

	// Audit API - Audit Vertical Slice
	if p.AuditModule != nil {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			p.AuditModule.RegisterRoutes(r)
		})
	}

	// Release Radar API - Radar Vertical Slice
	if p.RadarModule != nil {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			p.RadarModule.RegisterRoutes(r)
		})
	} else if p.RadarHandler != nil {
		r.Route("/api/radar", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/feed", p.RadarHandler.GetFeed)
			r.Get("/unread-count", p.RadarHandler.GetUnreadCount)
			r.Get("/artists", p.RadarHandler.GetLibraryArtists)
			r.With(auth.RequireRole("admin")).Post("/artists/{name}/custom-links", p.RadarHandler.UpdateCustomLinks)
			r.Get("/artists/{name}/discography", p.RadarHandler.GetArtistDiscography)
			r.With(auth.RequireRole("admin")).Post("/scan", p.RadarHandler.TriggerScan)
			r.Get("/progress", p.RadarHandler.GetScanProgress)
			r.With(auth.RequireRole("admin")).Post("/cancel", p.RadarHandler.CancelScan)
			r.With(auth.RequireRole("admin")).Post("/releases/{id}/status", p.RadarHandler.SetReleaseStatus)
		})
	}

	if app != nil {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method != http.MethodGet && r.Method != http.MethodHead) || isReservedBackendPath(r.URL.Path) {
				http.NotFound(w, r)
				return
			}
			app.ServeHTTP(w, r)
		})
	}

	return r
}

func isDownloadsDocumentRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if r.URL.Path != "/downloads" && r.URL.Path != "/downloads/" {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/html") || strings.Contains(accept, "application/xhtml+xml")
}

func isReservedBackendPath(requestPath string) bool {
	for _, prefix := range []string{"/api", "/downloads", "/files", "/tags", "/lyrics", "/auth", "/login", "/logout", "/static", "/legacy", "/app"} {
		if requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/") {
			return true
		}
	}
	return false
}

func appHandler(assets fs.FS) http.Handler {
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		prefix := "/"
		if strings.HasPrefix(name, "app/") {
			name = strings.TrimPrefix(name, "app/")
			prefix = "/app/"
		} else if name == "app" {
			name = ""
		}

		if name == "" || (name != "assets" && !strings.HasPrefix(name, "assets/") && !strings.Contains(path.Base(name), ".")) {
			index, err := fs.ReadFile(assets, "index.html")
			if err != nil {
				http.Error(w, "frontend unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			if r.Method != http.MethodHead {
				_, _ = w.Write(index)
			}
			return
		}
		if name == "assets" || !strings.HasPrefix(name, "assets/") || !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		if _, err := fs.Stat(assets, name); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.StripPrefix(prefix, files).ServeHTTP(w, r)
	})
}
