package accounts

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/db"
)

func newAuthTestHandler(t *testing.T) (*AuthHandler, *Repository, *config.Config) {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	cfg := &config.Config{SecretKey: strings.Repeat("s", 32), SessionCookieName: "test_session", SessionTTL: 3600}
	repo := NewRepository(database.Conn())
	return NewAuthHandler(cfg, repo), repo, cfg
}

func TestRegisterCreatesUserSessionAndNeverAdmin(t *testing.T) {
	handler, repo, cfg := newAuthTestHandler(t)
	cfg.SessionCookieSecure = true
	body := []byte(`{"email":"New.User@example.com","password":"a-long-enough-password"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	handler.Register(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || payload.User == nil || payload.User.Role != RoleUser || payload.User.Email != "new.user@example.com" {
		t.Fatalf("unexpected response: %+v", payload)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "test_session" || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected session cookie: %+v", cookies)
	}
	stored, _, err := repo.FindByEmail(req.Context(), "new.user@example.com")
	if err != nil || stored == nil || stored.Role != RoleUser {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
}

func TestRegisterRejectsWeakPasswordAndDuplicateEmail(t *testing.T) {
	handler, _, _ := newAuthTestHandler(t)
	request := func(password string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"email": "user@example.com", "password": password})
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
		req.RemoteAddr = "192.0.2.11:1234"
		rec := httptest.NewRecorder()
		handler.Register(rec, req)
		return rec
	}
	if got := request("short"); got.Code != http.StatusBadRequest {
		t.Fatalf("weak password status=%d", got.Code)
	}
	if got := request("long-enough-password"); got.Code != http.StatusOK {
		t.Fatalf("first registration status=%d body=%s", got.Code, got.Body.String())
	}
	if got := request("long-enough-password"); got.Code != http.StatusConflict {
		t.Fatalf("duplicate registration status=%d", got.Code)
	}
	if got := request("long-enough-password"); got.Code != http.StatusTooManyRequests {
		t.Fatalf("registration rate limit status=%d body=%s", got.Code, got.Body.String())
	}
}

func TestLoginUsesEmailAndRateLimitsFailures(t *testing.T) {
	handler, repo, _ := newAuthTestHandler(t)
	hash, err := auth.HashPassword("correct-password-long")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateUser(t.Context(), "user@example.com", hash); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"user@example.com","password":"wrong-password"}`))
		req.RemoteAddr = "192.0.2.12:1234"
		rec := httptest.NewRecorder()
		handler.Login(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d status=%d", i+1, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"user@example.com","password":"correct-password-long"}`))
	req.RemoteAddr = "192.0.2.12:1234"
	rec := httptest.NewRecorder()
	handler.Login(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRegisterRejectsOversizedRequestBody(t *testing.T) {
	handler, repo, _ := newAuthTestHandler(t)
	body := `{"email":"large@example.com","password":"a-long-enough-password","padding":"` + strings.Repeat("x", 8<<10) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	req.RemoteAddr = "192.0.2.13:1234"
	rec := httptest.NewRecorder()
	handler.Register(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized registration status=%d body=%s", rec.Code, rec.Body.String())
	}
	stored, _, err := repo.FindByEmail(req.Context(), "large@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if stored != nil {
		t.Fatal("oversized request created an account")
	}
}

func TestRegisterEnforcesUnicodeCharacterLimits(t *testing.T) {
	handler, _, _ := newAuthTestHandler(t)
	register := func(email, password, ip string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"email": email, "password": password})
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		handler.Register(rec, req)
		return rec
	}
	if got := register("short@example.com", strings.Repeat("я", 7), "192.0.2.20"); got.Code != http.StatusBadRequest {
		t.Fatalf("7 Unicode characters should be rejected: status=%d body=%s", got.Code, got.Body.String())
	}
	if got := register("unicode@example.com", strings.Repeat("я", 8), "192.0.2.21"); got.Code != http.StatusOK {
		t.Fatalf("8 Unicode characters should be accepted: status=%d body=%s", got.Code, got.Body.String())
	}
	if got := register("long@example.com", strings.Repeat("я", 72), "192.0.2.22"); got.Code != http.StatusOK {
		t.Fatalf("72 Unicode characters should be accepted: status=%d body=%s", got.Code, got.Body.String())
	}
	loginBody, _ := json.Marshal(map[string]string{"email": "long@example.com", "password": strings.Repeat("я", 72)})
	loginRequest := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(loginBody))
	loginRequest.RemoteAddr = "192.0.2.24:1234"
	loginResponse := httptest.NewRecorder()
	handler.Login(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("long Unicode password login status=%d body=%s", loginResponse.Code, loginResponse.Body.String())
	}
	if got := register("oversized@example.com", strings.Repeat("я", 73), "192.0.2.23"); got.Code != http.StatusBadRequest {
		t.Fatalf("73 Unicode characters should be rejected: status=%d body=%s", got.Code, got.Body.String())
	}
}

func TestConcurrentAuthLimits(t *testing.T) {
	handler, _, _ := newAuthTestHandler(t)
	for _, tc := range []struct {
		handle        http.HandlerFunc
		status, limit int
		body          string
	}{
		{handler.Login, http.StatusUnauthorized, 5, `{"email":"missing@example.test","password":"wrong"}`},
		{handler.Register, http.StatusBadRequest, 3, `{}`},
	} {
		start := make(chan struct{})
		results := make(chan int, 20)
		for range cap(results) {
			go func() {
				req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
				rec := httptest.NewRecorder()
				<-start
				tc.handle(rec, req)
				results <- rec.Code
			}()
		}
		close(start)
		counts := map[int]int{}
		for range cap(results) {
			counts[<-results]++
		}
		if counts[tc.status] != tc.limit || counts[http.StatusTooManyRequests] != cap(results)-tc.limit {
			t.Errorf("unexpected response counts %v", counts)
		}
	}
}

func TestAuthLimitsBoundAndExpire(t *testing.T) {
	h := NewAuthHandler(&config.Config{})
	for _, buckets := range []map[string]rateBucket{h.loginAttempts, h.registerCounts} {
		for i := range maxRateBuckets {
			buckets[strconv.Itoa(i)] = rateBucket{count: 1, until: time.Now().Add(time.Hour)}
		}
		if h.consumeRateLimit(buckets, "new", 3, time.Hour) || len(buckets) != maxRateBuckets {
			t.Fatal("exceeded capacity")
		}
		buckets["0"] = rateBucket{count: 3, until: time.Now().Add(-time.Hour)}
		h.nextSweep = time.Time{}
		if !h.consumeRateLimit(buckets, "new", 3, time.Hour) {
			t.Fatal("expired key did not free space")
		}
	}
}
