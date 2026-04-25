package backup

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	moderncsqlite "modernc.org/sqlite"
)

// DatabaseMode describes the active system database backend.
type DatabaseMode string

const (
	DatabaseModeUnknown  DatabaseMode = "unknown"
	DatabaseModePostgres DatabaseMode = "postgres"
	DatabaseModeSQLite   DatabaseMode = "sqlite"
)

type sqliteBackuper interface {
	NewBackup(string) (*moderncsqlite.Backup, error)
	NewRestore(string) (*moderncsqlite.Backup, error)
}

// DetectDatabaseMode infers the backend from the configured DSN/path.
func DetectDatabaseMode(dsn string) DatabaseMode {
	switch {
	case IsSQLiteDSN(dsn):
		return DatabaseModeSQLite
	case IsPostgresDSN(dsn):
		return DatabaseModePostgres
	default:
		return DatabaseModeUnknown
	}
}

// IsSQLiteDSN reports whether the DSN refers to a SQLite file/database path.
func IsSQLiteDSN(dsn string) bool {
	return SQLitePathFromDSN(dsn) != ""
}

// IsPostgresDSN reports whether the DSN is a PostgreSQL URL.
func IsPostgresDSN(dsn string) bool {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return false
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "postgres", "postgresql":
		return true
	default:
		return false
	}
}

// SQLitePathFromDSN extracts the filesystem path from a SQLite DSN.
// Returns an empty string if the DSN is clearly not SQLite.
func SQLitePathFromDSN(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return ""
	}
	if strings.EqualFold(dsn, ":memory:") || strings.HasPrefix(strings.ToLower(dsn), "file::memory:") {
		return ":memory:"
	}
	if IsPostgresDSN(dsn) {
		return ""
	}

	if strings.HasPrefix(strings.ToLower(dsn), "file:") {
		raw := strings.TrimPrefix(dsn, "file:")
		if idx := strings.IndexByte(raw, '?'); idx >= 0 {
			raw = raw[:idx]
		}
		raw = strings.TrimPrefix(raw, "//")
		if raw != "" {
			return raw
		}
	}

	u, err := url.Parse(dsn)
	if err == nil {
		switch strings.ToLower(u.Scheme) {
		case "sqlite", "file":
			path := strings.TrimSpace(u.Path)
			if path == "" {
				path = strings.TrimSpace(u.Opaque)
			}
			if path != "" {
				return path
			}
		case "":
			// fall through to raw-path handling below
		default:
			return ""
		}
	}

	// Raw filesystem paths are treated as SQLite database paths only when they
	// look like paths (contain a separator, are absolute, or use a common
	// SQLite file extension).
	if strings.Contains(dsn, "://") {
		return ""
	}
	if idx := strings.IndexByte(dsn, '?'); idx >= 0 {
		dsn = dsn[:idx]
	}
	if !looksLikeSQLitePath(dsn) {
		return ""
	}
	return dsn
}

func looksLikeSQLitePath(dsn string) bool {
	if dsn == "" {
		return false
	}
	if strings.HasPrefix(dsn, string(os.PathSeparator)) || strings.ContainsRune(dsn, os.PathSeparator) {
		return true
	}
	switch strings.ToLower(filepath.Ext(dsn)) {
	case ".db", ".sqlite", ".sqlite3", ".db3":
		return true
	default:
		return false
	}
}

func dumpSQLiteDatabase(ctx context.Context, dsn string, w io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open sqlite db: %w", err)
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open sqlite connection: %w", err)
	}
	defer conn.Close()

	tmp, err := os.CreateTemp("", "goclaw-sqlite-backup-*.db")
	if err != nil {
		return fmt.Errorf("create sqlite snapshot: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	if err := conn.Raw(func(driverConn any) error {
		backuper, ok := driverConn.(sqliteBackuper)
		if !ok {
			return fmt.Errorf("sqlite driver does not support backup API")
		}
		bck, err := backuper.NewBackup(tmpPath)
		if err != nil {
			return err
		}
		for more := true; more; {
			more, err = bck.Step(-1)
			if err != nil {
				_ = bck.Finish()
				return err
			}
		}
		return bck.Finish()
	}); err != nil {
		return fmt.Errorf("sqlite backup: %w", err)
	}

	f, err := os.Open(tmpPath)
	if err != nil {
		return fmt.Errorf("open sqlite snapshot: %w", err)
	}
	defer f.Close()

	if _, err := io.Copy(w, f); err != nil {
		return fmt.Errorf("copy sqlite snapshot: %w", err)
	}
	return nil
}

func restoreSQLiteDatabase(ctx context.Context, dsn string, dumpReader io.Reader) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tmp, err := os.CreateTemp("", "goclaw-sqlite-restore-*.db")
	if err != nil {
		return fmt.Errorf("create sqlite restore snapshot: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, dumpReader); err != nil {
		tmp.Close()
		return fmt.Errorf("write sqlite restore snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close sqlite restore snapshot: %w", err)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open sqlite db: %w", err)
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open sqlite connection: %w", err)
	}
	defer conn.Close()

	if err := conn.Raw(func(driverConn any) error {
		backuper, ok := driverConn.(sqliteBackuper)
		if !ok {
			return fmt.Errorf("sqlite driver does not support restore API")
		}
		bck, err := backuper.NewRestore(tmpPath)
		if err != nil {
			return err
		}
		for more := true; more; {
			more, err = bck.Step(-1)
			if err != nil {
				_ = bck.Finish()
				return err
			}
		}
		return bck.Finish()
	}); err != nil {
		return fmt.Errorf("sqlite restore: %w", err)
	}

	return nil
}
