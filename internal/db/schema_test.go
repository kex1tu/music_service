package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestFreshDatabaseUsesCanonicalSchemaV17(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()

	conn := database.Conn()
	for query, want := range map[string]int{
		"PRAGMA user_version": 17,
		"SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'": 25,
		"SELECT COUNT(*) FROM sqlite_schema WHERE type='index' AND name NOT LIKE 'sqlite_%'": 48,
		"SELECT COUNT(*) FROM sqlite_schema WHERE type='trigger' AND name NOT LIKE 'sqlite_%'": 13,
		"SELECT COUNT(*) FROM pragma_foreign_key_check": 0,
		"SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name IN ('missing_tracks','pinned_track_sources','soundcloud_uncensored_cache','download_source_selections','radio_history','artist_relations','censorship_evidence')": 0,
	} {
		var got int
		if err := conn.QueryRowContext(t.Context(), query).Scan(&got); err != nil { t.Fatalf("%s: %v", query, err) }
		if got != want { t.Fatalf("%s = %d, want %d", query, got, want) }
	}
	var integrity string
	if err := conn.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity_check = %q, err = %v", integrity, err)
	}
}

func TestOpeningV17DatabaseDoesNotChangeSchemaOrData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	database, err := Open(path)
	if err != nil { t.Fatal(err) }
	if _, err := database.Conn().ExecContext(t.Context(), "INSERT INTO app_settings(key, value) VALUES ('schema-test', 'preserved')"); err != nil { t.Fatal(err) }
	before := schemaFingerprint(t, database.Conn())
	if err := database.Close(); err != nil { t.Fatal(err) }

	reopened, err := Open(path)
	if err != nil { t.Fatal(err) }
	defer reopened.Close()
	if after := schemaFingerprint(t, reopened.Conn()); before != after { t.Fatal("opening an existing v17 database changed its schema") }
	var value string
	if err := reopened.Conn().QueryRowContext(t.Context(), "SELECT value FROM app_settings WHERE key='schema-test'").Scan(&value); err != nil { t.Fatal(err) }
	if value != "preserved" { t.Fatalf("existing data changed: got %q", value) }
	var version int
	if err := reopened.Conn().QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("user_version = %d, err = %v", version, err)
	}
}

func TestOpeningUnsupportedSchemaVersionsFailsWithoutChangingDatabase(t *testing.T) {
	for _, version := range []int{1, 16, 18} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "unsupported.db")
			raw, err := sql.Open("sqlite", "file:"+path)
			if err != nil { t.Fatal(err) }
			if _, err := raw.ExecContext(t.Context(), fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil { t.Fatal(err) }
			if err := raw.Close(); err != nil { t.Fatal(err) }

			opened, err := Open(path)
			if opened != nil { _ = opened.Close() }
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("user_version=%d", version)) {
				t.Fatalf("expected explicit rejection of version %d, got %v", version, err)
			}
			check, err := sql.Open("sqlite", "file:"+path)
			if err != nil { t.Fatal(err) }
			defer check.Close()
			var gotVersion, tables int
			if err := check.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&gotVersion); err != nil { t.Fatal(err) }
			if err := check.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil { t.Fatal(err) }
			if gotVersion != version || tables != 0 { t.Fatalf("rejected database was changed: version=%d tables=%d", gotVersion, tables) }
		})
	}
}

func TestOpeningUnversionedNonEmptyDatabaseFailsWithoutChangingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unversioned.db")
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil { t.Fatal(err) }
	if _, err := raw.ExecContext(t.Context(), "CREATE TABLE preserved(value TEXT); INSERT INTO preserved(value) VALUES ('keep')"); err != nil { t.Fatal(err) }
	if err := raw.Close(); err != nil { t.Fatal(err) }

	opened, err := Open(path)
	if opened != nil { _ = opened.Close() }
	if err == nil || !strings.Contains(err.Error(), "user_version=0") { t.Fatalf("expected rejection of non-empty unversioned database, got %v", err) }

	check, err := sql.Open("sqlite", "file:"+path)
	if err != nil { t.Fatal(err) }
	defer check.Close()
	var value string
	if err := check.QueryRowContext(t.Context(), "SELECT value FROM preserved").Scan(&value); err != nil { t.Fatal(err) }
	if value != "keep" { t.Fatalf("existing unversioned data changed: %q", value) }
}

func TestConcurrentFirstOpenInitializesSchemaOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.db")
	const workers = 6
	var wait sync.WaitGroup
	errors := make(chan error, workers)
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			database, err := Open(path)
			if err != nil { errors <- err; return }
			errors <- database.Close()
		}()
	}
	wait.Wait()
	close(errors)
	for err := range errors { if err != nil { t.Fatal(err) } }
	database, err := Open(path)
	if err != nil { t.Fatal(err) }
	defer database.Close()
	var tables int
	if err := database.Conn().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil { t.Fatal(err) }
	if tables != len(requiredTables) { t.Fatalf("tables = %d, want %d", tables, len(requiredTables)) }
}

func schemaFingerprint(t *testing.T, conn *sql.DB) string {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(), "SELECT type, name, COALESCE(sql, '') FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name")
	if err != nil { t.Fatal(err) }
	defer rows.Close()
	var fingerprint strings.Builder
	for rows.Next() {
		var kind, name, ddl string
		if err := rows.Scan(&kind, &name, &ddl); err != nil { t.Fatal(err) }
		fmt.Fprintf(&fingerprint, "%s|%s|%s\n", kind, name, ddl)
	}
	if err := rows.Err(); err != nil { t.Fatal(err) }
	return fingerprint.String()
}
