package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed schema.sql
var schemaDDL string

const schemaVersion = 17

var requiredTables = [...]string{
	"album_artists", "albums", "app_settings", "artists", "audit_issues",
	"censorship_cache", "censorship_cloud_usage", "censorship_evidence_archive",
	"censorship_items", "censorship_runs", "censorship_transcripts", "download_jobs",
	"genres", "library_artist_conflicts", "library_index_pending",
	"radar_download_receipt_history", "radar_download_receipts", "radar_release_artists",
	"radar_release_sources", "radar_releases", "release_tracklist", "track_genres",
	"tracked_artists", "tracks", "users",
}

var requiredIndexes = [...]string{
	"idx_album_artists_artist", "idx_albums_artist_id", "idx_albums_clean",
	"idx_albums_complete", "idx_albums_deezer", "idx_albums_search_title",
	"idx_artists_clean", "idx_artists_deezer_id", "idx_artists_name",
	"idx_audit_issues_entity", "idx_censorship_active", "idx_censorship_cache_last_used",
	"idx_censorship_current_file", "idx_censorship_current_reference", "idx_censorship_history",
	"idx_censorship_manual_audio", "idx_censorship_queue", "idx_download_jobs_artist_id",
	"idx_download_jobs_artist_id_unlinked", "idx_download_jobs_owner_created",
	"idx_download_jobs_status_created", "idx_genres_valid", "idx_library_artist_conflicts_resolved",
	"idx_library_index_pending_source", "idx_radar_release_artists_artist",
	"idx_radar_release_artists_release", "idx_radar_release_artists_unlinked",
	"idx_radar_release_artists_unlinked_name", "idx_radar_release_sources_lookup",
	"idx_radar_releases_artist_status", "idx_radar_releases_clean_title",
	"idx_radar_releases_is_radar", "idx_radar_releases_search_title",
	"idx_radar_releases_status", "idx_release_tracklist_artist", "idx_track_genres_genre",
	"idx_tracked_artists_artist_id", "idx_tracked_artists_artist_id_unlinked",
	"idx_tracked_artists_clean", "idx_tracked_artists_followed", "idx_tracks_album",
	"idx_tracks_artist_id", "idx_tracks_clean", "idx_tracks_hash", "idx_tracks_isrc",
	"idx_tracks_lyrics", "idx_tracks_path_valid", "idx_tracks_search_title",
}

var requiredTriggers = [...]string{
	"albums_search_insert", "albums_search_update", "link_new_artist",
	"link_radar_artists_insert", "link_radar_artists_update",
	"link_tracked_artists_artist_id_insert", "link_tracked_artists_update",
	"radar_releases_search_insert", "radar_releases_search_update",
	"tracks_lyrics_status_insert", "tracks_lyrics_status_update",
	"tracks_search_insert", "tracks_search_update",
}

// initializeSchema creates only a new, empty database. Existing databases must
// already use the current schema version; this application does not migrate them.
func (db *DB) initializeSchema() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	conn, err := db.conn.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("чтение PRAGMA user_version: %w", err)
	}
	if version == schemaVersion {
		return validateCurrentSchema(ctx, conn)
	}
	if version != 0 {
		return unsupportedSchemaVersion(version)
	}

	// Serialize first-time initialization. Another process may have created
	// the schema after the initial version check, so the version is read again.
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("начало транзакции инициализации SQLite: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("повторное чтение PRAGMA user_version: %w", err)
	}
	if version == schemaVersion {
		if err := validateCurrentSchema(ctx, conn); err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return fmt.Errorf("фиксация проверки SQLite: %w", err)
		}
		committed = true
		return nil
	}
	if version != 0 {
		return unsupportedSchemaVersion(version)
	}

	var objects int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'").Scan(&objects); err != nil {
		return fmt.Errorf("проверка пустоты SQLite: %w", err)
	}
	if objects != 0 {
		return fmt.Errorf("отказ от инициализации непустой БД SQLite с user_version=0: автоматическое обновление схемы отключено")
	}

	if _, err := conn.ExecContext(ctx, schemaDDL); err != nil {
		return fmt.Errorf("создание актуальной схемы SQLite v%d: %w", schemaVersion, err)
	}
	if err := validateCurrentSchema(ctx, conn); err != nil {
		return fmt.Errorf("проверка созданной схемы SQLite: %w", err)
	}
	if err := checkSchemaForeignKeys(ctx, conn); err != nil {
		return err
	}
	if err := checkSchemaIntegrity(ctx, conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("фиксация новой схемы SQLite: %w", err)
	}
	committed = true
	return nil
}

func unsupportedSchemaVersion(version int) error {
	return fmt.Errorf("неподдерживаемая версия схемы SQLite: user_version=%d, требуется %d; автоматические миграции отключены", version, schemaVersion)
}

func validateCurrentSchema(ctx context.Context, conn *sql.Conn) error {
	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("чтение версии схемы SQLite: %w", err)
	}
	if version != schemaVersion {
		return unsupportedSchemaVersion(version)
	}

	objects := map[string]map[string]bool{
		"table": {}, "index": {}, "trigger": {},
	}
	rows, err := conn.QueryContext(ctx, "SELECT type, name FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' AND type IN ('table', 'index', 'trigger')")
	if err != nil {
		return fmt.Errorf("чтение объектов схемы SQLite: %w", err)
	}
	for rows.Next() {
		var kind, name string
		if err := rows.Scan(&kind, &name); err != nil {
			rows.Close()
			return fmt.Errorf("чтение объекта схемы SQLite: %w", err)
		}
		if known := objects[kind]; known != nil {
			known[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("чтение объектов схемы SQLite: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("закрытие списка объектов схемы SQLite: %w", err)
	}

	for _, name := range requiredTables {
		if !objects["table"][name] {
			return fmt.Errorf("неполная схема SQLite v%d: отсутствует таблица %s", schemaVersion, name)
		}
	}
	for _, name := range requiredIndexes {
		if !objects["index"][name] {
			return fmt.Errorf("неполная схема SQLite v%d: отсутствует индекс %s", schemaVersion, name)
		}
	}
	for _, name := range requiredTriggers {
		if !objects["trigger"][name] {
			return fmt.Errorf("неполная схема SQLite v%d: отсутствует триггер %s", schemaVersion, name)
		}
	}
	return nil
}

func checkSchemaForeignKeys(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return fmt.Errorf("foreign_key_check новой схемы SQLite: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent string
		var rowID sql.NullInt64
		var key int
		if err := rows.Scan(&table, &rowID, &parent, &key); err != nil {
			return fmt.Errorf("чтение foreign_key_check: %w", err)
		}
		return fmt.Errorf("foreign_key_check новой схемы SQLite: нарушена ссылка %s (rowid %v, FK %d) → %s", table, rowID, key, parent)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("foreign_key_check новой схемы SQLite: %w", err)
	}
	return nil
}

func checkSchemaIntegrity(ctx context.Context, conn *sql.Conn) error {
	var result string
	if err := conn.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("integrity_check новой схемы SQLite: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check новой схемы SQLite: %s", result)
	}
	return nil
}
