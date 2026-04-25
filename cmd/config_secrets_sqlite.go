//go:build sqlite || sqliteonly

package cmd

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
)

func openConfigSecretsStore(cfg *config.Config) (store.ConfigSecretsStore, func(), error) {
	sqlitePath := strings.TrimSpace(cfg.Database.SQLitePath)
	if sqlitePath == "" {
		sqlitePath = filepath.Join(cfg.ResolvedDataDir(), "goclaw.db")
	}
	db, err := sql.Open("sqlite", sqlitePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open sqlite db: %w", err)
	}
	cleanup := func() { _ = db.Close() }
	return sqlitestore.NewSQLiteConfigSecretsStore(db, os.Getenv("GOCLAW_ENCRYPTION_KEY")), cleanup, nil
}
