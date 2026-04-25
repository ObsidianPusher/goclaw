package backup

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func openTestSQLiteDB(t *testing.T, path string) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := db.Ping(); err != nil {
		t.Fatalf("ping sqlite db: %v", err)
	}
	return db
}

func TestSQLitePathFromDSN(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/tmp/goclaw.db", "/tmp/goclaw.db"},
		{"file:/tmp/goclaw.db?_txlock=immediate", "/tmp/goclaw.db"},
		{"file:///tmp/goclaw.db", "/tmp/goclaw.db"},
		{"postgres://user@localhost/db", ""},
		{":memory:", ":memory:"},
	}

	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			if got := SQLitePathFromDSN(tc.in); got != tc.want {
				t.Fatalf("SQLitePathFromDSN(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRunPreflight_SQLiteMode(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "goclaw.db")
	db := openTestSQLiteDB(t, dbPath)
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO t (name) VALUES (?)`, "alpha"); err != nil {
		t.Fatalf("insert row: %v", err)
	}

	result := RunPreflight(context.Background(), dbPath, dir, "")
	if result.DatabaseEngine != string(DatabaseModeSQLite) {
		t.Fatalf("DatabaseEngine = %q, want %q", result.DatabaseEngine, DatabaseModeSQLite)
	}
	if !result.DatabaseToolReady {
		t.Fatalf("DatabaseToolReady = false, want true")
	}
	if !result.PgDumpAvailable {
		t.Fatalf("PgDumpAvailable = false, want true for sqlite compatibility")
	}
	for _, check := range result.Checks {
		if check.Name == "pg_dump" {
			t.Fatalf("sqlite preflight should not include pg_dump check: %+v", result.Checks)
		}
	}
}

func TestSQLiteBackupAndRestore_RoundTrip(t *testing.T) {
	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "source.db")
	srcDB := openTestSQLiteDB(t, srcPath)

	if _, err := srcDB.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := srcDB.Exec(`INSERT INTO items (name) VALUES (?)`, "alpha"); err != nil {
		t.Fatalf("insert row: %v", err)
	}

	archivePath := filepath.Join(t.TempDir(), "backup.tar.gz")
	manifest, err := Run(context.Background(), Options{
		DSN:           srcPath,
		OutputPath:    archivePath,
		CreatedBy:     "test",
		GoclawVersion: "dev",
		SchemaVersion: 7,
		ExcludeFiles:  true,
	})
	if err != nil {
		t.Fatalf("Run sqlite backup: %v", err)
	}
	if manifest.PgDumpVersion != "sqlite" {
		t.Fatalf("PgDumpVersion = %q, want sqlite", manifest.PgDumpVersion)
	}

	dstPath := filepath.Join(t.TempDir(), "restore.db")
	restoreResult, err := Restore(context.Background(), RestoreOptions{
		ArchivePath: archivePath,
		DSN:         dstPath,
		DryRun:      false,
		SkipFiles:   true,
		Force:       true,
	})
	if err != nil {
		t.Fatalf("Restore sqlite backup: %v", err)
	}
	if !restoreResult.DatabaseRestored {
		t.Fatalf("DatabaseRestored = false, want true")
	}

	dstDB := openTestSQLiteDB(t, dstPath)
	var count int
	if err := dstDB.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&count); err != nil {
		t.Fatalf("query restored rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("restored row count = %d, want 1", count)
	}
	var name string
	if err := dstDB.QueryRow(`SELECT name FROM items WHERE id = 1`).Scan(&name); err != nil {
		t.Fatalf("query restored row: %v", err)
	}
	if name != "alpha" {
		t.Fatalf("restored name = %q, want alpha", name)
	}
}
