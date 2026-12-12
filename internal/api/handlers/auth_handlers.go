package handlers

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/features/accounts"
)

type AuthHandler struct {
	cfg   *config.Config
	users *accounts.Repository

	mu             sync.Mutex
	loginFailures  map[string]rateBucket
	registerCounts map[string]rateBucket
}

type rateBucket struct {
	count int
	until time.Time
}

func NewAuthHandler(cfg *config.Config, repositories ...*accounts.Repository) *AuthHandler {
	var users *accounts.Repository
	if len(repositories) > 0 {
		users = repositories[0]
	}
	return &AuthHandler{
		cfg: cfg, users: users,
		loginFailures: make(map[string]rateBucket),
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
	User    *auth.Principal  `json:"user,omitempty"`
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
	email, err := accounts.NormalizeEmail(email)
	if err != nil || req.Password == "" {
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}
	key := clientIP(r) + "\x00" + email
	if h.loginRateLimited(key) {
		http.Error(w, `{"error":"too many login attempts"}`, http.StatusTooManyRequests)
		return
	}
	user, passwordHash, err := h.users.FindByEmail(r.Context(), email)
	if err != nil {
		http.Error(w, `{"error":"authentication unavailable"}`, http.StatusInternalServerError)
		return
	}
	if user == nil || !auth.CheckPasswordHash(req.Password, passwordHash) {
		h.recordLoginFailure(key)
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
	email, err := accounts.NormalizeEmail(req.Email)
	if err != nil {
		http.Error(w, `{"error":"invalid email"}`, http.StatusBadRequest)
		return
	}
	if utf8.RuneCountInString(req.Password) < 12 || len([]byte(req.Password)) > 72 {
		http.Error(w, `{"error":"password must contain at least 12 characters and no more than 72 bytes"}`, http.StatusBadRequest)
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		http.Error(w, `{"error":"account creation failed"}`, http.StatusInternalServerError)
		return
	}
	user, err := h.users.CreateUser(r.Context(), email, hash)
	if err == accounts.ErrEmailAlreadyRegistered {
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
	response := map[string]any{"login": "", "email": "", "role": "", "authenticated": false}
	if h.users != nil {
		token := ""
		if cookie, err := r.Cookie(h.sessionPolicy(r).Name); err == nil {
			token = cookie.Value
		} else if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
			token = strings.TrimPrefix(header, "Bearer ")
		}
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

func (h *AuthHandler) loginRateLimited(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	bucket := h.loginFailures[key]
	if !now.Before(bucket.until) {
		delete(h.loginFailures, key)
		return false
	}
	return bucket.count >= 5
}

func (h *AuthHandler) recordLoginFailure(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	bucket := h.loginFailures[key]
	if !now.Before(bucket.until) {
		bucket = rateBucket{until: now.Add(15 * time.Minute)}
	}
	bucket.count++
	h.loginFailures[key] = bucket
}

func (h *AuthHandler) clearLoginFailures(key string) {
	h.mu.Lock()
	delete(h.loginFailures, key)
	h.mu.Unlock()
}

func (h *AuthHandler) consumeRateLimit(buckets map[string]rateBucket, key string, limit int, window time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	bucket := buckets[key]
	if !now.Before(bucket.until) {
		bucket = rateBucket{until: now.Add(window)}
	}
	if bucket.count >= limit {
		buckets[key] = bucket
		return false
	}
	bucket.count++
	buckets[key] = bucket
	if len(buckets) > 10000 {
		for candidate, item := range buckets {
			if !now.Before(item.until) {
				delete(buckets, candidate)
			}
		}
	}
	return true
}

func clientIP(r *http.Request) string {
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
