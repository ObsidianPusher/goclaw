package cmd

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
	"github.com/nextlevelbuilder/goclaw/internal/upgrade"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

func upgradeCmd() *cobra.Command {
	var dryRun bool
	var status bool
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade SQLite schema and run data migrations",
		Long:  "Applies pending SQLite schema changes and Go-based data hooks. Safe to run multiple times (idempotent).",
		RunE: func(cmd *cobra.Command, args []string) error {
			if status {
				return runUpgradeStatus()
			}
			return runUpgrade(dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be done without applying changes")
	cmd.Flags().BoolVar(&status, "status", false, "show current upgrade status")
	return cmd
}

func openUpgradeDB() (*sql.DB, error) {
	cfg, err := config.Load(resolveConfigPath())
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	return sqlitestore.OpenDB(sqliteDatabasePath(cfg, cfg.ResolvedDataDir()))
}

func runUpgradeStatus() error {
	db, err := openUpgradeDB()
	if err != nil {
		return err
	}
	defer db.Close()

	fmt.Printf("  App version:     %s (protocol %d)\n", Version, protocol.ProtocolVersion)
	s, err := upgrade.CheckSchema(db)
	if err != nil {
		return fmt.Errorf("check schema: %w", err)
	}

	fmt.Printf("  Schema current:  %d\n", s.CurrentVersion)
	fmt.Printf("  Schema required: %d\n", s.RequiredVersion)
	if s.Compatible {
		fmt.Println("  Status:          UP TO DATE")
	} else if s.CurrentVersion > s.RequiredVersion {
		fmt.Println("  Status:          BINARY TOO OLD")
	} else if s.Dirty {
		fmt.Println("  Status:          DIRTY (failed migration)")
	} else {
		fmt.Printf("  Status:          UPGRADE NEEDED (%d -> %d)\n", s.CurrentVersion, s.RequiredVersion)
	}

	pending, err := upgrade.PendingHooks(context.Background(), db)
	if err == nil && len(pending) > 0 {
		fmt.Printf("\n  Pending data hooks: %d\n", len(pending))
		for _, name := range pending {
			fmt.Printf("    - %s\n", name)
		}
	}
	return nil
}

func runUpgrade(dryRun bool) error {
	db, err := openUpgradeDB()
	if err != nil {
		return err
	}
	defer db.Close()

	s, err := upgrade.CheckSchema(db)
	if err != nil {
		return fmt.Errorf("check schema: %w", err)
	}

	fmt.Printf("  App version:     %s (protocol %d)\n", Version, protocol.ProtocolVersion)
	fmt.Printf("  Schema current:  %d\n", s.CurrentVersion)
	fmt.Printf("  Schema required: %d\n", s.RequiredVersion)
	fmt.Println()

	if s.Dirty {
		return ErrUpgradeFailed
	}
	if s.CurrentVersion > s.RequiredVersion {
		return ErrUpgradeFailed
	}

	if dryRun {
		if s.NeedsMigration {
			fmt.Printf("  Would apply SQLite migrations: v%d -> v%d\n", s.CurrentVersion, s.RequiredVersion)
		} else {
			fmt.Println("  SQLite schema is up to date.")
		}
		pending, err := upgrade.PendingHooks(context.Background(), db)
		if err == nil && len(pending) > 0 {
			fmt.Printf("  Would run %d data hook(s):\n", len(pending))
			for _, name := range pending {
				fmt.Printf("    - %s\n", name)
			}
		}
		return nil
	}

	if s.NeedsMigration {
		fmt.Print("  Applying SQLite migrations... ")
		if err := sqlitestore.EnsureSchema(db); err != nil {
			fmt.Println("FAILED")
			return fmt.Errorf("ensure schema: %w", err)
		}
		if err := sqlitestore.EnsurePerformance(db); err != nil {
			return fmt.Errorf("ensure performance: %w", err)
		}
		fmt.Printf("OK (v%d -> v%d)\n", s.CurrentVersion, sqlitestore.SchemaVersion)
	} else {
		fmt.Println("  SQLite schema is up to date.")
	}

	fmt.Print("  Running data hooks... ")
	count, err := upgrade.RunPendingHooks(context.Background(), db)
	if err != nil {
		fmt.Println("FAILED")
		return fmt.Errorf("data hooks: %w", err)
	}
	if count > 0 {
		fmt.Printf("%d applied\n", count)
	} else {
		fmt.Println("none pending")
	}

	fmt.Println()
	fmt.Println("  Upgrade complete.")
	return nil
}

var ErrUpgradeFailed = fmt.Errorf("upgrade cannot proceed")

func checkSchemaOrAutoUpgrade(path string) error {
	db, err := sqlitestore.OpenDB(path)
	if err != nil {
		return fmt.Errorf("schema check: connect: %w", err)
	}
	defer db.Close()

	s, err := upgrade.CheckSchema(db)
	if err != nil {
		return fmt.Errorf("schema check: %w", err)
	}
	if s.Compatible {
		slog.Info("schema check passed", "current", s.CurrentVersion, "required", s.RequiredVersion)
		return nil
	}

	if cfg, err := config.Load(resolveConfigPath()); err == nil && cfg.Runtime.AutoUpgrade {
		slog.Info("auto-upgrade: applying migrations", "from", s.CurrentVersion, "to", s.RequiredVersion)
		if err := sqlitestore.EnsureSchema(db); err != nil {
			return fmt.Errorf("auto-upgrade: ensure schema: %w", err)
		}
		if count, hErr := upgrade.RunPendingHooks(context.Background(), db); hErr != nil {
			return fmt.Errorf("auto-upgrade: data hooks: %w", hErr)
		} else if count > 0 {
			slog.Info("auto-upgrade: data hooks applied", "count", count)
		}
		slog.Info("auto-upgrade complete")
		return nil
	}

	return fmt.Errorf("schema is not compatible: current=%d required=%d", s.CurrentVersion, s.RequiredVersion)
}
