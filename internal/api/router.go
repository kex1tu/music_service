package api

import (
	"html/template"
	"io/fs"
	"net/http"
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

	// Parse HTML templates (supports both modular components/modals and single index.html)
	tmpl, _ := template.ParseFS(web.Assets, "templates/*.html", "templates/components/*.html", "templates/modals/*.html")

	appAssets := web.AppAssets()
	var app http.Handler
	if appAssets != nil {
		app = appHandler(appAssets)
	}
	primaryReact := app != nil && p.Config.FrontendPrimary != "legacy"

	legacyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Preserve the historical root MusicBrainz callback.
		if r.URL.Query().Get("code") != "" {
			if p.TagEditorModule != nil {
				p.TagEditorModule.MusicBrainzCallback(w, r)
			} else if p.TagHandler != nil {
				p.TagHandler.MusicBrainzCallback(w, r)
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method == http.MethodHead {
			return
		}
		if tmpl != nil && tmpl.Lookup("index.html") != nil {
			if err := tmpl.ExecuteTemplate(w, "index.html", nil); err == nil {
				return
			}
		}
		indexHTML, err := web.Assets.ReadFile("templates/index.html")
		if err != nil {
			http.Error(w, "failed to read index.html", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(indexHTML)
	})
	legacyRedirect := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := "/legacy/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusPermanentRedirect)
	})

	// Legacy HTML is a frontend route, not an API operation. Dispatch it before
	// Chi's API route table so the OpenAPI contract remains API-only.
	// /downloads is both the React page and the existing JSON queue endpoint.
	// Browser document requests negotiate HTML; fetch/API requests keep JSON.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				if r.URL.Path == "/legacy" {
					legacyRedirect.ServeHTTP(w, r)
					return
				}
				if r.URL.Path == "/legacy/" || strings.HasPrefix(r.URL.Path, "/legacy/") {
					legacyHandler.ServeHTTP(w, r)
					return
				}
				if r.URL.Path == "/downloads" || r.URL.Path == "/downloads/" {
					w.Header().Add("Vary", "Accept")
					if primaryReact && isDownloadsDocumentRequest(r) {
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

	// Legacy assets remain isolated from Vite's /assets directory.
	staticFS, err := fs.Sub(web.Assets, "static")
	if err == nil {
		r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	}

	rootHandler := http.Handler(legacyHandler)
	if primaryReact {
		rootHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()
			// The tag editor is still a Legacy handoff until its migration is complete.
			if query.Get("code") != "" || query.Get("tagEditorJob") != "" {
				legacyHandler.ServeHTTP(w, r)
				return
			}
			app.ServeHTTP(w, r)
		})
	}
	r.Get("/", rootHandler.ServeHTTP)
	r.Head("/", rootHandler.ServeHTTP)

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
		r.Post("/logout", p.AuthHandler.Logout)
		r.Get("/me", p.AuthHandler.Me)
	})

	// Protected Endpoints
	authMiddleware := auth.Middleware(p.Config.SecretKey, auth.Policy{Name: p.Config.SessionCookieName, TTL: p.Config.SessionTTL, Secure: p.Config.SessionCookieSecure})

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
				r.Get("/login", p.TagHandler.MusicBrainzLogin)
				r.Get("/status", p.TagHandler.MusicBrainzStatus)
				r.Post("/disconnect", p.TagHandler.MusicBrainzDisconnect)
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
		r.Post("/", p.LyricsHandler.SaveLyrics)
		r.Delete("/", p.LyricsHandler.DeleteLyrics)
	})

	// FileManager API - FileManager & Streaming Vertical Slice
	if p.FileManagerModule != nil {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			p.FileManagerModule.RegisterRoutes(r)
		})
	} else if p.FileHandler != nil {
		// Tracks API (Audio Streaming with Range, Metadata, Covers)
		r.Route("/api/tracks", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/{id}/stream", p.FileHandler.StreamTrack)
			r.Get("/{id}/metadata", p.FileHandler.GetTrackMetadata)
			r.Get("/{id}/cover", p.FileHandler.GetTrackCover)
		})

		// Library API & VPN Obfuscation Alias (xHTTP chunks)
		r.Route("/api/library", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/tracks", p.FileHandler.ListLibraryTracks)
			r.Get("/stream/{id}/chunks", p.FileHandler.StreamTrack)
			r.Get("/stream/{id}/chunks/*", p.FileHandler.StreamTrack)
		})

		// Files API & Library Audit
		r.Route("/files", func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/", p.FileHandler.ListFiles)
			r.Delete("/", p.FileHandler.DeleteFile)
			r.Get("/stream", p.FileHandler.StreamAudio)
			r.Get("/search", p.FileHandler.SearchLibrary)
			if p.TagEditorModule == nil {
				r.Post("/rename-pattern", p.FileHandler.RenamePattern)
			}

			if p.AuditModule == nil {
				r.Route("/audit", func(r chi.Router) {
					r.Get("/search", p.FileHandler.SearchLibrary)
					r.Get("/summary", p.FileHandler.AuditSummary)
					r.Post("/refresh", p.FileHandler.RefreshAudit)
					r.Get("/invalid-paths", p.FileHandler.InvalidPaths)
					r.Post("/fix-path", p.FileHandler.FixPath)
					r.Post("/fix-all-paths", p.FileHandler.FixAllPaths)
					r.Get("/missing-lyrics", p.FileHandler.MissingLyrics)
					r.Post("/missing-lyrics/fetch-all", p.FileHandler.BatchLyricsFetch)
					r.Get("/missing-lyrics/progress", p.FileHandler.BatchLyricsProgress)
					r.Get("/missing-covers", p.FileHandler.MissingCovers)
					r.Post("/missing-covers/backfill", p.FileHandler.BackfillAlbumCover)
					r.Post("/missing-covers/backfill-all", p.FileHandler.BatchCoversBackfill)
					r.Get("/missing-covers/progress", p.FileHandler.BatchCoversProgress)
					r.Post("/missing-covers/cancel", p.FileHandler.CancelCoversBatch)
					r.Post("/normalize-navidrome", p.FileHandler.NormalizeNavidrome)
					r.Get("/duplicates", p.FileHandler.Duplicates)
					r.Post("/duplicates/fix", p.FileHandler.FixDuplicates)
					r.Post("/duplicates/fix-all", p.FileHandler.FixAllDuplicates)
					r.Get("/non-en-genres", p.FileHandler.NonEnGenres)
					r.Post("/retag-genres", p.FileHandler.RetagGenres)
					r.Post("/reorganize", p.FileHandler.ReorganizeLibrary)
					r.Get("/incomplete-albums", p.FileHandler.IncompleteAlbums)
					r.Get("/incomplete-albums/catalog-match", p.FileHandler.CatalogMatch)
					r.Get("/incomplete-albums/editor-data", p.FileHandler.BackfillEditorData)
					r.Get("/incomplete-albums/backfill-editor-data", p.FileHandler.BackfillEditorData)
					r.Post("/incomplete-albums/download-missing", p.FileHandler.DownloadMissing)
					r.Get("/tag-issues", p.FileHandler.TagIssues)
					r.Post("/tag-issues/fix", p.FileHandler.FixTagIssue)
					r.Post("/tag-issues/fix-safe", p.FileHandler.FixSafeTagIssues)
					r.Post("/tag-issues/fix-selected", p.FileHandler.FixSelectedTagIssues)
					r.Post("/tag-issues/fix-all", p.FileHandler.FixAllTagIssues)
					r.Get("/tag-issues/catalog-match", p.FileHandler.CatalogMatchTrack)
					r.Get("/tag-issues/catalog-match-album", p.FileHandler.CatalogMatchAlbum)
					r.Post("/tag-issues/apply-catalog", p.FileHandler.ApplyCatalogTags)
					r.Post("/tag-issues/apply-catalog-album", p.FileHandler.ApplyCatalogAlbum)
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
			r.Post("/artists/{name}/custom-links", p.RadarHandler.UpdateCustomLinks)
			r.Get("/artists/{name}/discography", p.RadarHandler.GetArtistDiscography)
			r.Post("/scan", p.RadarHandler.TriggerScan)
			r.Get("/progress", p.RadarHandler.GetScanProgress)
			r.Post("/cancel", p.RadarHandler.CancelScan)
			r.Post("/releases/{id}/status", p.RadarHandler.SetReleaseStatus)
		})
	}

	if primaryReact {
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
