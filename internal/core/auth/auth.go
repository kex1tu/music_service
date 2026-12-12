package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Principal struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type UserLookup interface {
	GetUserByID(ctx context.Context, id string) (*Principal, error)
}

type JobOwnerLookup interface {
	GetJobOwner(ctx context.Context, id string) (ownerID string, exists bool, err error)
	GetJobTrackPaths(ctx context.Context, id string) ([]string, error)
}

// StagingJobID returns the owner-bearing job ID from a canonical staging path.
func StagingJobID(value string) (string, bool) {
	value = strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	if strings.HasPrefix(value, "tmp_downloads/") || strings.HasPrefix(value, "tmp/") {
		value = strings.TrimPrefix(strings.TrimPrefix(value, "tmp_downloads/"), "tmp/")
		parts := strings.Split(value, "/")
		if len(parts) == 0 || parts[0] == "" {
			return "", true
		}
		return parts[0], true
	}
	value = strings.TrimPrefix(value, "./")
	parts := strings.Split(value, "/")
	if len(parts) < 2 || parts[0] == "" || (parts[1] != "raw" && parts[1] != "converted") {
		return "", false
	}
	return parts[0], true
}

type principalContextKey struct{}

func WithPrincipal(ctx context.Context, principal *Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(*Principal)
	return principal, ok && principal != nil
}

// DatabaseMiddleware validates the signed user ID against the live account record.
func DatabaseMiddleware(secretKey string, users UserLookup, ps ...Policy) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ""
			if cookie, err := r.Cookie(policy(ps).Name); err == nil && cookie.Value != "" {
				token = cookie.Value
			} else if qToken := r.URL.Query().Get("token"); qToken != "" {
				token = qToken
			} else if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(authHdr, "Bearer ") {
				token = strings.TrimPrefix(authHdr, "Bearer ")
			}
			if token == "" {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			userID, valid := ValidateSessionToken(token, secretKey, ps...)
			if !valid || users == nil {
				http.Error(w, `{"error":"invalid session"}`, http.StatusUnauthorized)
				return
			}
			principal, err := users.GetUserByID(r.Context(), userID)
			if err != nil || principal == nil {
				http.Error(w, `{"error":"invalid session"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), principal)))
		})
	}
}

func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			if principal.Role != role {
				http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CookieName is the HTTP cookie key for session authorization.
const CookieName = "session_token"

type Policy struct {
	Name   string
	TTL    int
	Secure bool
}

func policy(ps []Policy) Policy {
	p := Policy{Name: CookieName, TTL: 7 * 24 * 3600}
	if len(ps) > 0 {
		p = ps[0]
		if p.Name == "" {
			p.Name = CookieName
		}
		if p.TTL <= 0 {
			p.TTL = 7 * 24 * 3600
		}
	}
	return p
}

const passwordHashPrefix = "mm-sha256-bcrypt-v1:"

func bcryptPasswordInput(password string) []byte {
	sum := sha256.Sum256([]byte("music-manager password v1\x00" + password))
	return []byte(hex.EncodeToString(sum[:]))
}

// HashPassword hashes a domain-separated digest so Unicode passwords up to
// 72 characters fit within bcrypt's byte limit.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(bcryptPasswordInput(password), bcrypt.DefaultCost)
	return passwordHashPrefix + string(hash), err
}

// ValidPasswordHash rejects pre-change bcrypt hashes before bootstrap or registration.
func ValidPasswordHash(hash string) bool {
	if !strings.HasPrefix(hash, passwordHashPrefix) {
		return false
	}
	_, err := bcrypt.Cost([]byte(strings.TrimPrefix(hash, passwordHashPrefix)))
	return err == nil
}

// CheckPasswordHash verifies passwords created with HashPassword.
func CheckPasswordHash(password, hash string) bool {
	if !ValidPasswordHash(hash) {
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(hash, passwordHashPrefix)), bcryptPasswordInput(password))
	return err == nil
}

// CreateSessionToken creates an HMAC-signed session string: login:timestamp:signature
func CreateSessionToken(login, secretKey string) string {
	cleanLogin := strings.ReplaceAll(login, ":", "_")
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	payload := cleanLogin + ":" + ts
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + ":" + sig
}

// ValidateSessionToken verifies HMAC signature and expiration (7 days).
func ValidateSessionToken(token, secretKey string, ps ...Policy) (string, bool) {
	p := policy(ps)
	parts := strings.Split(token, ":")
	if len(parts) != 3 {
		return "", false
	}
	login := parts[0]
	tsStr := parts[1]
	sig := parts[2]

	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return "", false
	}

	now := time.Now().Unix()
	// Disallow timestamps more than 5 minutes in the future, and expired after 7 days
	if ts > now+300 || ts < now-int64(p.TTL) {
		return "", false
	}

	payload := login + ":" + tsStr
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(payload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return "", false
	}

	return login, true
}

// SetSessionCookie sets an HTTP-only SameSite=Strict session cookie.
func SetSessionCookie(w http.ResponseWriter, token string, ps ...Policy) {
	p := policy(ps)
	http.SetCookie(w, &http.Cookie{
		Name:     p.Name,
		Secure:   p.Secure,
		Value:    token,
		Path:     "/",
		MaxAge:   p.TTL,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// ClearSessionCookie deletes the session cookie.
func ClearSessionCookie(w http.ResponseWriter, ps ...Policy) {
	p := policy(ps)
	http.SetCookie(w, &http.Cookie{
		Name:     p.Name,
		Secure:   p.Secure,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// Middleware verifies authentication for protected routes.
func Middleware(secretKey string, ps ...Policy) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ""
			if cookie, err := r.Cookie(policy(ps).Name); err == nil && cookie.Value != "" {
				token = cookie.Value
			} else if qToken := r.URL.Query().Get("token"); qToken != "" {
				token = qToken
			} else if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(authHdr, "Bearer ") {
				token = strings.TrimPrefix(authHdr, "Bearer ")
			}

			if token == "" {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			_, valid := ValidateSessionToken(token, secretKey, ps...)
			if !valid {
				http.Error(w, `{"error":"invalid session"}`, http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
