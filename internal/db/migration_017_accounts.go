package db

import (
	"context"
	"database/sql"
)

func migrateAccounts(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, `
		CREATE TABLE users (
			id TEXT PRIMARY KEY NOT NULL,
			email TEXT NOT NULL COLLATE NOCASE UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL CHECK(role IN ('user', 'admin')),
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		ALTER TABLE download_jobs
			ADD COLUMN owner_user_id TEXT REFERENCES users(id) ON DELETE SET NULL;
		CREATE INDEX idx_download_jobs_owner_created
			ON download_jobs(owner_user_id, created_at DESC);
	`)
	return err
}
