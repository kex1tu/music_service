package api

import (
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/features/accounts"
	featureAudit "music-manager/internal/features/audit"
	"music-manager/internal/features/downloader"
	featureFileManager "music-manager/internal/features/filemanager"
	featureLyrics "music-manager/internal/features/lyrics"
	featureRadar "music-manager/internal/features/radar"
	featureTagEditor "music-manager/internal/features/tageditor"
	"music-manager/web"
)

type RouterParams struct {
	Config            *config.Config
	AuthHandler       *accounts.AuthHandler
	Users             auth.UserLookup
	DownloaderModule  *downloader.Module
	AuditModule       *featureAudit.Module
	TagEditorModule   *featureTagEditor.Module
	FileManagerModule *featureFileManager.Module
	RadarModule       *featureRadar.Module
	LyricsHandler     *featureLyrics.LyricsHandler
}

// Keep query parameters (including nested preview URLs) out of access logs.
// Only the formatter sees this copy. Handlers still receive the original URI.
type pathLogFormatter struct{ middleware.DefaultLogFormatter }

func (f *pathLogFormatter) NewLogEntry(r *http.Request) middleware.LogEntry {
	request := *r
	request.RequestURI = r.URL.EscapedPath()
	return f.DefaultLogFormatter.NewLogEntry(&request)
}

// Only the configured immediate peer may supply the rightmost X-Forwarded-For.
// Missing or malformed values leave the socket address in context.
func trustedProxyIP(proxy netip.Addr) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		forwarded := middleware.ClientIPFromXFF()(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if middleware.GetClientIPAddr(r.Context()) == proxy {
				forwarded.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NewRouter constructs and configures the main Chi HTTP router.
func NewRouter(p RouterParams) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromRemoteAddr)
	if p.Config.TrustedProxyIP.IsValid() {
		r.Use(trustedProxyIP(p.Config.TrustedProxyIP))
	}
	r.Use(middleware.RequestLogger(&pathLogFormatter{middleware.DefaultLogFormatter{Logger: log.Default(), NoColor: true}}))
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
		if app == nil {
			http.NotFound(w, r)
			return
		}
		app.ServeHTTP(w, r)
	}
	r.Get("/", rootHandler)
	r.Head("/", rootHandler)

	// Keep the former React mount as a compatibility alias. The application
	// detects this basename at startup; Vite assets themselves live at /music-assets.
	if app != nil {
		r.Get("/music-assets/*", app.ServeHTTP)
		r.Head("/music-assets/*", app.ServeHTTP)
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
	for _, prefix := range []string{"/api", "/downloads", "/files", "/tags", "/lyrics", "/auth", "/login", "/logout", "/static", "/legacy", "/assets", "/music-assets", "/app"} {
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

		// The retired asset namespace must never fall through to the SPA shell.
		if name == "assets" || strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		if name == "" || (name != "music-assets" && !strings.HasPrefix(name, "music-assets/") && !strings.Contains(path.Base(name), ".")) {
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
		if !strings.HasPrefix(name, "music-assets/") || !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		if info, err := fs.Stat(assets, name); err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.StripPrefix(prefix, files).ServeHTTP(w, r)
	})
}
