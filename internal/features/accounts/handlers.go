package accounts

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
)

type AuthHandler struct {
	cfg   *config.Config
	users *Repository

	mu             sync.Mutex
	nextSweep      time.Time
	loginAttempts  map[string]rateBucket
	registerCounts map[string]rateBucket
}

type rateBucket struct {
	count int
	until time.Time
}

func NewAuthHandler(cfg *config.Config, repositories ...*Repository) *AuthHandler {
	var users *Repository
	if len(repositories) > 0 {
		users = repositories[0]
	}
	return &AuthHandler{
		cfg: cfg, users: users,
		loginAttempts:  make(map[string]rateBucket),
		registerCounts: make(map[string]rateBucket),
	}
}

type loginRequest struct {
	Email    string `json:"email"`
	Login    string `json:"login,omitempty"`
	Password string `json:"password"`
}

type authResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	User    *auth.Principal `json:"user,omitempty"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if h.users == nil {
		http.Error(w, `{"error":"authentication unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	email := req.Email
	if email == "" {
		email = req.Login // Compatibility with the previous React account form.
	}
	email, err := NormalizeEmail(email)
	if err != nil || req.Password == "" {
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}
	key := clientIP(r) + "\x00" + email
	// Reserve before lookup and bcrypt so parallel failures cannot all pass.
	if !h.consumeRateLimit(h.loginAttempts, key, 5, 15*time.Minute) {
		http.Error(w, `{"error":"too many login attempts"}`, http.StatusTooManyRequests)
		return
	}
	user, passwordHash, err := h.users.FindByEmail(r.Context(), email)
	if err != nil {
		http.Error(w, `{"error":"authentication unavailable"}`, http.StatusInternalServerError)
		return
	}
	if user == nil || !auth.CheckPasswordHash(req.Password, passwordHash) {
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}
	h.clearLoginFailures(key)
	h.establishSession(w, r, user)
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if h.users == nil {
		http.Error(w, `{"error":"authentication unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	ip := clientIP(r)
	if !h.consumeRateLimit(h.registerCounts, ip, 3, time.Hour) {
		http.Error(w, `{"error":"too many registration attempts"}`, http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	email, err := NormalizeEmail(req.Email)
	if err != nil {
		http.Error(w, `{"error":"invalid email"}`, http.StatusBadRequest)
		return
	}
	if count := utf8.RuneCountInString(req.Password); count < 8 || count > 72 {
		http.Error(w, `{"error":"password must contain 8 to 72 characters"}`, http.StatusBadRequest)
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		http.Error(w, `{"error":"account creation failed"}`, http.StatusInternalServerError)
		return
	}
	user, err := h.users.CreateUser(r.Context(), email, hash)
	if err == ErrEmailAlreadyRegistered {
		http.Error(w, `{"error":"email already registered"}`, http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, `{"error":"account creation failed"}`, http.StatusInternalServerError)
		return
	}
	h.establishSession(w, r, user)
}

func (h *AuthHandler) establishSession(w http.ResponseWriter, r *http.Request, user *auth.Principal) {
	token := auth.CreateSessionToken(user.ID, h.cfg.SecretKey)
	auth.SetSessionCookie(w, token, h.sessionPolicy(r))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(authResponse{
		Success: true, Message: "Авторизация успешна", User: user,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSessionCookie(w, h.sessionPolicy(r))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	response := map[string]any{"login": "", "authenticated": false}
	if h.users != nil {
		token := auth.SessionToken(r, h.sessionPolicy(r).Name)
		if userID, valid := auth.ValidateSessionToken(token, h.cfg.SecretKey, h.sessionPolicy(r)); valid {
			if user, err := h.users.GetUserByID(r.Context(), userID); err == nil && user != nil {
				response["login"] = user.Email
				response["email"] = user.Email
				response["role"] = user.Role
				response["authenticated"] = true
				response["user"] = user
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (h *AuthHandler) clearLoginFailures(key string) {
	h.mu.Lock()
	delete(h.loginAttempts, key)
	h.mu.Unlock()
}

const maxRateBuckets = 10000

func (h *AuthHandler) consumeRateLimit(buckets map[string]rateBucket, key string, limit int, window time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if !now.Before(h.nextSweep) {
		for _, counts := range []map[string]rateBucket{h.loginAttempts, h.registerCounts} {
			for candidate, item := range counts {
				if !now.Before(item.until) {
					delete(counts, candidate)
				}
			}
		}
		h.nextSweep = now.Add(time.Minute)
	}
	bucket, exists := buckets[key]
	if !exists && len(buckets) >= maxRateBuckets {
		return false // Never evict active limits to accommodate new keys.
	}
	if !now.Before(bucket.until) {
		bucket = rateBucket{until: now.Add(window)}
	}
	if bucket.count >= limit {
		return false
	}
	bucket.count++
	buckets[key] = bucket
	return true
}

func clientIP(r *http.Request) string {
	if ip := middleware.GetClientIP(r.Context()); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(r.RemoteAddr, "[]")
}

func (h *AuthHandler) sessionPolicy(r *http.Request) auth.Policy {
	name := h.cfg.SessionCookieName
	if name == "" {
		name = auth.CookieName
	}
	return auth.Policy{Name: name, TTL: h.cfg.SessionTTL, Secure: h.cfg.SessionCookieSecure || r.TLS != nil}
}
