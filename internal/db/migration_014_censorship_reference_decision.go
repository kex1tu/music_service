package db

import (
	"context"
	"database/sql"
)

// Keep historical notes and decisions unchanged. An older decision that used
// reference audio must be reconfirmed rather than adopting an unverified hash.
func migrateCensorshipReferenceDecision(ctx context.Context, conn *sql.Conn) error {
	_, err := conn.ExecContext(ctx, "ALTER TABLE censorship_items ADD COLUMN manual_reference_audio_hash TEXT NOT NULL DEFAULT ''")
	return err
}
