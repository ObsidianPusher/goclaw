package cmd

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
	"github.com/nextlevelbuilder/goclaw/internal/upgrade"
)

func migrateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "SQLite schema management",
	}
	cmd.AddCommand(migrateUpCmd())
	cmd.AddCommand(migrateDownCmd())
	cmd.AddCommand(migrateVersionCmd())
	cmd.AddCommand(migrateForceCmd())
	cmd.AddCommand(migrateGotoCmd())
	cmd.AddCommand(migrateDropCmd())
	return cmd
}

func openMigrationDB() (*sql.DB, error) {
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	return sqlitestore.OpenDB(sqliteDatabasePath(cfg, cfg.ResolvedDataDir()))
}

func migrateUpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "up",
		Short: "Apply all pending SQLite migrations",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := openMigrationDB()
			if err != nil {
				return err
			}
			defer db.Close()
			if err := sqlitestore.EnsureSchema(db); err != nil {
				return fmt.Errorf("ensure schema: %w", err)
			}
			if err := sqlitestore.EnsurePerformance(db); err != nil {
				return fmt.Errorf("ensure performance: %w", err)
			}
			count, hookErr := upgrade.RunPendingHooks(context.Background(), db)
			if hookErr != nil {
				slog.Warn("data hooks failed", "error", hookErr)
			} else if count > 0 {
				slog.Info("data hooks applied", "count", count)
			}
			slog.Info("migration complete", "version", sqlitestore.SchemaVersion)
			return nil
		},
	}
}

func migrateDownCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "down",
		Short: "Roll back migrations (SQLite no-op)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("SQLite-only builds do not support rollback; restore from backup instead")
		},
	}
}

func migrateVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show current SQLite schema version",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := openMigrationDB()
			if err != nil {
				return err
			}
			defer db.Close()
			var version int
			if err := db.QueryRow(`SELECT version FROM schema_version LIMIT 1`).Scan(&version); err != nil {
				return err
			}
			fmt.Printf("version: %d\n", version)
			return nil
		},
	}
}

func migrateForceCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "force <version>",
		Short: "Force set SQLite schema version (no migration applied)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			version, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid version: %w", err)
			}
			db, err := openMigrationDB()
			if err != nil {
				return err
			}
			defer db.Close()
			if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL PRIMARY KEY)`); err != nil {
				return err
			}
			if _, err := db.Exec(`DELETE FROM schema_version`); err != nil {
				return err
			}
			if _, err := db.Exec(`INSERT INTO schema_version (version) VALUES (?)`, version); err != nil {
				return fmt.Errorf("force version: %w", err)
			}
			slog.Info("forced version", "version", version)
			return nil
		},
	}
}

func migrateGotoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "goto <version>",
		Short: "Migrate schema version (SQLite: up to latest only)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			version, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid version: %w", err)
			}
			if version > sqlitestore.SchemaVersion {
				return fmt.Errorf("requested version %d is newer than SQLite schema version %d", version, sqlitestore.SchemaVersion)
			}
			db, err := openMigrationDB()
			if err != nil {
				return err
			}
			defer db.Close()
			if err := sqlitestore.EnsureSchema(db); err != nil {
				return fmt.Errorf("ensure schema: %w", err)
			}
			if _, err := db.Exec(`UPDATE schema_version SET version = ?`, version); err != nil {
				return fmt.Errorf("migrate goto: %w", err)
			}
			slog.Info("migrated to version", "version", version)
			return nil
		},
	}
}

func migrateDropCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "drop",
		Short: "Drop all tables and reset the database",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("SQLite-only builds do not support destructive drop; remove the database file instead")
		},
	}
}
