package cmd

import (
	"path/filepath"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

// systemDatabaseDSN resolves the active database connection string/path for
// backup and restore operations. SQLite gets the resolved file path, while
// PostgreSQL keeps the configured DSN.
func systemDatabaseDSN(cfg *config.Config, dataDir string) string {
	backend := strings.TrimSpace(cfg.Database.StorageBackend)
	if backend == "" {
		backend = defaultStorageBackend()
	}

	switch backend {
	case "sqlite":
		sqlitePath := strings.TrimSpace(cfg.Database.SQLitePath)
		if sqlitePath == "" {
			sqlitePath = filepath.Join(dataDir, "goclaw.db")
		}
		return sqlitePath
	default:
		return strings.TrimSpace(cfg.Database.PostgresDSN)
	}
}
