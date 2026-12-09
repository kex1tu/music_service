package db

import (
	"context"
	"database/sql"
)

// Receipts survive deletion of a queue job. A lost HTTP response must not
// authorize another download when the original job is no longer visible.
func migrateRadarDownloadReceipts(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, `
		CREATE TABLE radar_download_receipts (
			release_id INTEGER PRIMARY KEY REFERENCES radar_releases(id) ON DELETE CASCADE,
			job_id TEXT NOT NULL
		)`)
	return err
}
