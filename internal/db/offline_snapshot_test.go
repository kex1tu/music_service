package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareOfflineSnapshotPreservesWALData(t *testing.T) {
	ctx := t.Context()
	directory := t.TempDir()
	sourcePath := filepath.Join(directory, "source.db")
	source, err := Open(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()

	writer, err := source.Conn().Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.ExecContext(ctx, "PRAGMA wal_autocheckpoint = 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.ExecContext(ctx, "INSERT INTO app_settings(key, value) VALUES ('wal-only', 'committed')"); err != nil {
		t.Fatal(err)
	}
	var journalMode string
	if err := writer.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	walInfo, err := os.Stat(sourcePath + "-wal")
	if err != nil {
		t.Fatalf("WAL file was not created: %v", err)
	}
	if walInfo.Size() == 0 {
		t.Fatal("WAL file is empty")
	}

	deployPath := filepath.Join(directory, "deploy.db")
	copySQLiteFile(t, sourcePath, deployPath)
	copySQLiteFile(t, sourcePath+"-wal", deployPath+"-wal")
	if err := PrepareOfflineSnapshot(ctx, deployPath); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(deployPath + suffix); !os.IsNotExist(err) {
			t.Fatalf("unexpected SQLite sidecar %s: %v", suffix, err)
		}
	}

	raw, err := sql.Open("sqlite", "file:"+deployPath)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if version != schemaVersion {
		raw.Close()
		t.Fatalf("snapshot user_version = %d, want %d", version, schemaVersion)
	}
	var value, integrity string
	if err := raw.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key='wal-only'").Scan(&value); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if err := raw.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	if value != "committed" || integrity != "ok" {
		t.Fatalf("snapshot data=%q integrity=%q", value, integrity)
	}

	restored, err := Open(deployPath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var restoredValue string
	if err := restored.Conn().QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key='wal-only'").Scan(&restoredValue); err != nil {
		t.Fatal(err)
	}
	if restoredValue != "committed" {
		t.Fatalf("reopened snapshot data = %q", restoredValue)
	}
}

func copySQLiteFile(t *testing.T, source, destination string) {
	t.Helper()
	contents, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, contents, 0600); err != nil {
		t.Fatal(err)
	}
}
