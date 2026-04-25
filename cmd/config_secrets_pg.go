//go:build !sqlite && !sqliteonly

package cmd

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/pg"
)

func openConfigSecretsStore(cfg *config.Config) (store.ConfigSecretsStore, func(), error) {
	if cfg.Database.PostgresDSN == "" {
		return nil, nil, fmt.Errorf("postgres DSN not configured; set GOCLAW_POSTGRES_DSN")
	}
	db, err := sql.Open("pgx", cfg.Database.PostgresDSN)
	if err != nil {
		return nil, nil, fmt.Errorf("open db: %w", err)
	}
	cleanup := func() { _ = db.Close() }
	return pg.NewPGConfigSecretsStore(db, os.Getenv("GOCLAW_ENCRYPTION_KEY")), cleanup, nil
}
