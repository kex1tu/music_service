package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/config"
	"music-manager/internal/core/auth"
	"music-manager/internal/db"
	"music-manager/internal/features/accounts"
)

func TestLoginHTTPSUsesConfiguredCookie(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "auth-policy.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()
	hash, err := auth.HashPassword("fixture-password")
	if err != nil { t.Fatal(err) }
	repo := accounts.NewRepository(database.Conn())
	if _, err := repo.BootstrapAdmin(context.Background(), "admin@example.test", hash); err != nil { t.Fatal(err) }

	h := NewAuthHandler(&config.Config{
		SecretKey: "fixture-session-key", SessionCookieName: "custom_session", SessionTTL: 60,
	}, repo)
	r := httptest.NewRequest("POST", "https://example.test/login", strings.NewReader(`{"email":"admin@example.test","password":"fixture-password"}`))
	w := httptest.NewRecorder()
	h.Login(w, r)
	if w.Code != 200 {
		t.Fatalf("login: %d body=%s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected a session cookie")
	}
	c := cookies[0]
	if c.Name != "custom_session" || c.MaxAge != 60 || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("bad session cookie: %+v", c)
	}
}
