//go:build sqlite && !sqliteonly

package cmd

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/edition"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
	"github.com/nextlevelbuilder/goclaw/internal/tracing"
)

// setupStoresAndTracing creates stores (PG or SQLite based on config), tracing collector,
// snapshot worker, and wires cron config.
// Built with -tags sqlite: supports both backends, selected via GOCLAW_STORAGE_BACKEND env.
func setupStoresAndTracing(
	cfg *config.Config,
	dataDir string,
	msgBus *bus.MessageBus,
) (*store.Stores, *tracing.Collector, *tracing.SnapshotWorker) {
	var stores *store.Stores

	if backend := cfg.Database.StorageBackend; backend != "" && backend != "sqlite" {
		slog.Warn("non-sqlite storage_backend ignored; sqlite is the only supported runtime backend", "value", backend)
	}

	sqlitePath := cfg.Database.SQLitePath
	if sqlitePath == "" {
		sqlitePath = filepath.Join(dataDir, "goclaw.db")
	}
	storeCfg := store.StoreConfig{
		SQLitePath:       sqlitePath,
		StorageBackend:   "sqlite",
		EncryptionKey:    cfg.Database.EncryptionKey,
		SkillsStorageDir: filepath.Join(dataDir, "skills-store"),
	}
	s, err := sqlitestore.NewSQLiteStores(storeCfg)
	if err != nil {
		slog.Error("failed to create SQLite stores", "error", err, "path", sqlitePath)
		os.Exit(1)
	}
	stores = s
	// SQLite backend auto-defaults to Lite edition unless explicitly overridden.
	if cfg.Runtime.Edition == "" {
		edition.SetCurrent(edition.Lite)
		slog.Info("edition: lite (auto, sqlite backend)")
	}
	slog.Info("storage backend: sqlite", "path", sqlitePath)

	traceCollector, snapshotWorker := wireTracingAndCron(cfg, stores, msgBus, dataDir)
	return stores, traceCollector, snapshotWorker
}
