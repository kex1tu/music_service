package db

import (
	"context"
	"database/sql"
)

// Preserve prior receipts and the expected receipt of the latest confirmed
// replay. Older retry requests can never authorize a second replacement.
func migrateRadarReceiptReplays(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, `
		ALTER TABLE radar_download_receipts ADD COLUMN previous_job_id TEXT NOT NULL DEFAULT '';
		CREATE TABLE radar_download_receipt_history (
			release_id INTEGER NOT NULL REFERENCES radar_releases(id) ON DELETE CASCADE,
			job_id TEXT NOT NULL,
			PRIMARY KEY (release_id, job_id)
		)`)
	return err
}
