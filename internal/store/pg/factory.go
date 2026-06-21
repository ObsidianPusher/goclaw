package pg

import (
	"fmt"
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
)

// NewPGStores creates all stores backed by SQLite.
func NewPGStores(cfg store.StoreConfig) (*store.Stores, error) {
	sqlitePath := cfg.SQLitePath
	if sqlitePath == "" {
		sqlitePath = filepath.Join(config.ExecutableDir(), "data", "goclaw.db")
	}

	skillsDir := cfg.SkillsStorageDir
	if skillsDir == "" {
		skillsDir = filepath.Join(config.ExecutableDir(), "data", "skills-store")
	}

	stores, err := sqlitestore.NewSQLiteStores(store.StoreConfig{
		SQLitePath:       sqlitePath,
		EncryptionKey:    cfg.EncryptionKey,
		SkillsStorageDir: skillsDir,
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	return stores, nil
}
