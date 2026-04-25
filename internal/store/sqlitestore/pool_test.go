//go:build sqlite || sqliteonly

package sqlitestore

import (
	"path/filepath"
	"testing"
)

func TestOpenDB_CreatesParentDirectory(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "nested", "db", "goclaw.db")
	db, err := OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := db.Ping(); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
}
