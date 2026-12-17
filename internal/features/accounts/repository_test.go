package accounts

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"music-manager/internal/core/auth"
	"music-manager/internal/db"
)

func TestBootstrapAdminClaimsLegacyJobsAndIsOneTime(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	_, err = database.Conn().ExecContext(context.Background(), `
		INSERT INTO download_jobs (id, status, source, url)
		VALUES ('legacy-job', 'READY', 'deezer', 'https://example.com/album/1')
	`)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("a-secure-bootstrap-password")
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	admin, err := repo.BootstrapAdmin(context.Background(), " Admin@Example.com ", hash)
	if err != nil {
		t.Fatal(err)
	}
	if admin.Role != RoleAdmin || admin.Email != "admin@example.com" {
		t.Fatalf("unexpected bootstrap user: %+v", admin)
	}
	var owner string
	if err := database.Conn().QueryRowContext(context.Background(),
		"SELECT owner_user_id FROM download_jobs WHERE id='legacy-job'").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != admin.ID {
		t.Fatalf("legacy job owner=%q, want %q", owner, admin.ID)
	}
	if _, err := repo.BootstrapAdmin(context.Background(), "second@example.com", hash); !errors.Is(err, ErrBootstrapAlreadyUsed) {
		t.Fatalf("second bootstrap error=%v, want ErrBootstrapAlreadyUsed", err)
	}
	count, err := repo.Count(context.Background())
	if err != nil || count != 1 {
		t.Fatalf("user count=%d err=%v, want 1", count, err)
	}
}

func TestCreateUserNormalizesEmailAndCannotCreateAdmin(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	hash, err := auth.HashPassword("a-regular-user-password")
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(database.Conn())
	user, err := repo.CreateUser(context.Background(), " User@Example.com ", hash)
	if err != nil {
		t.Fatal(err)
	}
	if user.Role != RoleUser || user.Email != "user@example.com" {
		t.Fatalf("unexpected user: %+v", user)
	}
	if _, err := repo.CreateUser(context.Background(), "USER@example.com", hash); !errors.Is(err, ErrEmailAlreadyRegistered) {
		t.Fatalf("duplicate email error=%v, want ErrEmailAlreadyRegistered", err)
	}
	if got, err := repo.GetUserByID(context.Background(), user.ID); err != nil || got == nil || got.Role != RoleUser {
		t.Fatalf("lookup got=%+v err=%v", got, err)
	}
}

func TestNormalizeEmailRejectsDisplayNamesAndMalformedAddresses(t *testing.T) {
	for _, value := range []string{"", "not-an-email", "@x.y", "a@", "a@@x.y", "a@b .c", "a..b@x.y", strings.Repeat("я", 126) + "@x.y", "Name <user@example.com>", "a@b", "user@example.com\nBcc: x@y.z"} {
		if _, err := NormalizeEmail(value); err == nil {
			t.Errorf("NormalizeEmail(%q) unexpectedly succeeded", value)
		}
	}
	if _, err := NormalizeEmail(strings.Repeat("Я", 125) + "@x.y"); err != nil {
		t.Errorf("254-byte email rejected: %v", err)
	}
	if got, err := NormalizeEmail(" USER@Example.COM "); err != nil || got != "user@example.com" {
		t.Fatalf("NormalizeEmail result=%q err=%v", got, err)
	}
}
