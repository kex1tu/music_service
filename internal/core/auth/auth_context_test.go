package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type testUserLookup struct { principal *Principal }
func (s testUserLookup) GetUserByID(context.Context, string) (*Principal, error) { return s.principal, nil }

func TestDatabaseMiddlewareResolvesPrincipalAndEnforcesRole(t *testing.T) {
	const secret = "database-backed-session-secret"
	principal := &Principal{ID:"user-123", Email:"user@example.com", Role:"user"}
	mw := DatabaseMiddleware(secret, testUserLookup{principal}, Policy{Name:CookieName, TTL:3600})
	handler := mw(RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name:CookieName, Value:CreateSessionToken(principal.ID, secret)})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden { t.Fatalf("role status=%d", rec.Code) }

	userHandler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := PrincipalFromContext(r.Context())
		if !ok || got.ID != principal.ID || got.Email != principal.Email { t.Errorf("principal=%+v ok=%v", got, ok) }
		w.WriteHeader(http.StatusNoContent)
	}))
	req = httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name:CookieName, Value:CreateSessionToken(principal.ID, secret)})
	rec = httptest.NewRecorder()
	userHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent { t.Fatalf("authenticated status=%d", rec.Code) }
}

func TestDatabaseMiddlewareRejectsDeletedAccount(t *testing.T) {
	const secret = "database-backed-session-secret"
	mw := DatabaseMiddleware(secret, testUserLookup{nil})
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.AddCookie(&http.Cookie{Name:CookieName, Value:CreateSessionToken("deleted-user", secret)})
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(http.ResponseWriter,*http.Request){ t.Fatal("handler should not run") })).ServeHTTP(rec,req)
	if rec.Code != http.StatusUnauthorized { t.Fatalf("status=%d", rec.Code) }
}
