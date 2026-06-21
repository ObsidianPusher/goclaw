package cmd

import (
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

// sqliteDatabasePath resolves the active SQLite database file path.
func sqliteDatabasePath(cfg *config.Config, dataDir string) string {
	sqlitePath := cfg.Database.SQLitePath
	if sqlitePath == "" {
		sqlitePath = filepath.Join(dataDir, "goclaw.db")
	}
	return sqlitePath
}

// systemDatabaseDSN resolves the active SQLite database path for backup and
// restore operations.
func systemDatabaseDSN(cfg *config.Config, dataDir string) string {
	return sqliteDatabasePath(cfg, dataDir)
}
