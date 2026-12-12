package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"music-manager/internal/core/auth"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

var (
	ErrEmailAlreadyRegistered = errors.New("email is already registered")
	ErrBootstrapAlreadyUsed   = errors.New("administrator bootstrap is only available before the first account is created")
	ErrInvalidEmail            = errors.New("invalid email address")
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func NormalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	if email == "" || len(email) > 254 || strings.ContainsAny(email, "\r\n\x00") {
		return "", ErrInvalidEmail
	}
	parsed, err := mail.ParseAddress(email)
	parts := strings.Split(email, "@")
	if err != nil || parsed.Address != email || len(parts) != 2 || !strings.Contains(parts[1], ".") {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func (r *Repository) GetUserByID(ctx context.Context, id string) (*auth.Principal, error) {
	var user auth.Principal
	err := r.db.QueryRowContext(ctx, `
		SELECT id, email, role FROM users WHERE id = ?
	`, id).Scan(&user.ID, &user.Email, &user.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &user, err
}

func (r *Repository) FindByEmail(ctx context.Context, value string) (*auth.Principal, string, error) {
	email, err := NormalizeEmail(value)
	if err != nil {
		return nil, "", err
	}
	var user auth.Principal
	var passwordHash string
	err = r.db.QueryRowContext(ctx, `
		SELECT id, email, role, password_hash FROM users WHERE email = ?
	`, email).Scan(&user.ID, &user.Email, &user.Role, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	return &user, passwordHash, err
}

func (r *Repository) CreateUser(ctx context.Context, value, passwordHash string) (*auth.Principal, error) {
	email, err := NormalizeEmail(value)
	if err != nil {
		return nil, err
	}
	if _, err := bcrypt.Cost([]byte(passwordHash)); err != nil {
		return nil, fmt.Errorf("invalid password hash: %w", err)
	}
	user := &auth.Principal{ID: uuid.NewString(), Email: email, Role: RoleUser}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, role) VALUES (?, ?, ?, ?)
	`, user.ID, user.Email, passwordHash, user.Role)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique constraint failed: users.email") {
			return nil, ErrEmailAlreadyRegistered
		}
		return nil, err
	}
	return user, nil
}

func (r *Repository) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}

// BootstrapAdmin atomically creates the first administrator and assigns all legacy jobs.
// The SQL guard ensures two concurrent bootstrap processes cannot both become the first admin.
func (r *Repository) BootstrapAdmin(ctx context.Context, value, passwordHash string) (*auth.Principal, error) {
	email, err := NormalizeEmail(value)
	if err != nil {
		return nil, err
	}
	if _, err := bcrypt.Cost([]byte(passwordHash)); err != nil {
		return nil, fmt.Errorf("invalid ADMIN_PASSWORD_HASH: %w", err)
	}
	user := &auth.Principal{ID: uuid.NewString(), Email: email, Role: RoleAdmin}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, role)
		SELECT ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM users)
	`, user.ID, user.Email, passwordHash, user.Role)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique constraint failed: users.email") {
			return nil, ErrEmailAlreadyRegistered
		}
		return nil, err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if inserted != 1 {
		return nil, ErrBootstrapAlreadyUsed
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE download_jobs SET owner_user_id = ? WHERE owner_user_id IS NULL
	`, user.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return user, nil
}
