package cmd

import (
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
)

func onboardCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "onboard",
		Short: "Quick setup — configure SQLite, generate keys, run migrations",
		Run: func(cmd *cobra.Command, args []string) {
			runOnboard()
		},
	}
}

func runOnboard() {
	fmt.Println("╔══════════════════════════════════════════════╗")
	fmt.Println("║        GoClaw — Quick Setup                 ║")
	fmt.Println("╚══════════════════════════════════════════════╝")
	fmt.Println()

	cfgPath := resolveConfigPath()
	cfg := config.Default()
	if _, err := os.Stat(cfgPath); err == nil {
		if loaded, err := config.Load(cfgPath); err == nil {
			cfg = loaded
		}
	}

	sqlitePath := sqliteDatabasePath(cfg, cfg.ResolvedDataDir())
	fmt.Printf("  Using SQLite database: %s\n", sqlitePath)
	fmt.Print("  Testing SQLite connection... ")
	if err := testSQLiteConnection(sqlitePath); err != nil {
		fmt.Println("FAILED")
		fmt.Printf("  Error: %v\n", err)
		fmt.Println("  Please check your configuration and try again: ./goclaw onboard")
		return
	}
	fmt.Println("OK")

	gatewayToken := cfg.Gateway.Token
	generatedToken := false
	if gatewayToken == "" {
		gatewayToken = onboardGenerateToken(16)
		generatedToken = true
	}

	encryptionKey := cfg.Database.EncryptionKey
	generatedEncKey := false
	if encryptionKey == "" {
		encryptionKey = onboardGenerateToken(32)
		generatedEncKey = true
	}

	fmt.Print("  Running migrations... ")
	db, err := sqlitestore.OpenDB(sqlitePath)
	if err != nil {
		fmt.Printf("FAILED: %v\n", err)
		fmt.Println("  You can run it manually later: ./goclaw migrate up")
	} else {
		if err := sqlitestore.EnsureSchema(db); err != nil {
			fmt.Printf("FAILED: %v\n", err)
			fmt.Println("  You can run it manually later: ./goclaw migrate up")
		} else {
			fmt.Println("OK")
		}
		_ = db.Close()
	}

	fmt.Print("  Seeding placeholder providers... ")
	if err := seedOnboardPlaceholders(sqlitePath, encryptionKey); err != nil {
		fmt.Printf("FAILED: %v\n", err)
	} else {
		fmt.Println("OK")
	}

	if cfg.Gateway.Host == "" {
		cfg.Gateway.Host = "0.0.0.0"
	}
	if cfg.Gateway.Port == 0 {
		cfg.Gateway.Port = 18790
	}
	cfg.Database.SQLitePath = sqlitePath
	cfg.Gateway.Token = gatewayToken
	cfg.Database.EncryptionKey = encryptionKey

	if err := config.Save(cfgPath, cfg); err != nil {
		fmt.Printf("  Error saving config: %v\n", err)
		os.Exit(1)
	}

	port := strconv.Itoa(cfg.Gateway.Port)
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════╗")
	fmt.Println("║           Setup Complete!                    ║")
	fmt.Println("╚══════════════════════════════════════════════╝")
	fmt.Println()

	if generatedToken || generatedEncKey {
		fmt.Println("── Generated Secrets (shown once, saved to config.json) ──")
		fmt.Println()
		if generatedToken {
			fmt.Printf("  Gateway Token:   %s\n", gatewayToken)
		}
		if generatedEncKey {
			fmt.Printf("  Encryption Key:  %s\n", encryptionKey)
		}
		fmt.Println()
		fmt.Println("  ⚠  These keys are shown only once. They are saved in:")
		fmt.Printf("    → %s\n", cfgPath)
		fmt.Println()
	}

	fmt.Println("── Files ──")
	fmt.Println()
	fmt.Printf("  Config:    %s  (gateway host/port + secrets)\n", cfgPath)
	fmt.Println()

	fmt.Println("── Next Steps ──")
	fmt.Println()
	fmt.Println("  1. Start the gateway:")
	fmt.Printf("     ./goclaw\n")
	fmt.Println()
	fmt.Println("  2. Run the configuration wizard:")
	fmt.Println("     goclaw setup")
	fmt.Println()
	fmt.Println("  3. Or open the dashboard:")
	fmt.Printf("     http://localhost:%s\n", port)
	fmt.Println()
	fmt.Println("     The setup wizard will guide you through:")
	fmt.Println("     → Provider & API key configuration")
	fmt.Println("     → Model selection & verification")
	fmt.Println("     → Agent creation")
	fmt.Println("     → Channel setup (optional)")
	fmt.Println()
}
