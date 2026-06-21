package cmd

import (
	"log/slog"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
	"github.com/nextlevelbuilder/goclaw/internal/tracing"
)

func setupStoresAndTracing(cfg *config.Config, dataDir string, msgBus *bus.MessageBus) (*store.Stores, *tracing.Collector, *tracing.SnapshotWorker) {
	storeCfg := store.StoreConfig{
		SQLitePath:      sqliteDatabasePath(cfg, dataDir),
		EncryptionKey:    cfg.Database.EncryptionKey,
		SkillsStorageDir: cfg.ResolvedSkillsStorageDir(),
	}

	stores, err := sqlitestore.NewSQLiteStores(storeCfg)
	if err != nil {
		slog.Error("sqlite stores init failed", "error", err)
		return nil, nil, nil
	}

	traceCollector, snapshotWorker := wireTracingAndCron(cfg, stores, msgBus, dataDir)
	return stores, traceCollector, snapshotWorker
}
