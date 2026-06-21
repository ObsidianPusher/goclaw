package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
)

// testSQLiteConnection verifies connectivity to SQLite with a 5s timeout.
func testSQLiteConnection(path string) error {
	db, err := sqlitestore.OpenDB(path)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return db.PingContext(ctx)
}

// defaultPlaceholderProviders defines disabled placeholder providers seeded for
// UI discoverability. Users can later enable and configure them via the dashboard.
var defaultPlaceholderProviders = []store.LLMProviderData{
	{Name: "openai", DisplayName: "OpenAI", ProviderType: store.ProviderOpenAICompat, APIBase: "https://api.openai.com/v1", Enabled: false},
	{Name: "anthropic", DisplayName: "Anthropic", ProviderType: store.ProviderAnthropicNative, APIBase: "https://api.anthropic.com", Enabled: false},
}

// seedOnboardPlaceholders opens a SQLite store and seeds disabled placeholder providers
// so they appear in the UI for easy configuration.
func seedOnboardPlaceholders(sqlitePath, encryptionKey string) error {
	storeCfg := store.StoreConfig{
		SQLitePath:    sqlitePath,
		EncryptionKey: encryptionKey,
	}
	stores, err := sqlitestore.NewSQLiteStores(storeCfg)
	if err != nil {
		return fmt.Errorf("open SQLite stores: %w", err)
	}

	if stores.Providers == nil {
		return nil
	}

	ctx := context.Background()

	// Build a set of existing api_base values to avoid overwriting user-configured entries.
	existing, err := stores.Providers.ListProviders(ctx)
	if err != nil {
		return fmt.Errorf("list providers: %w", err)
	}
	existingBases := make(map[string]bool, len(existing))
	for _, p := range existing {
		if p.APIBase != "" {
			existingBases[p.APIBase] = true
		}
	}

	seeded := 0
	for _, ph := range defaultPlaceholderProviders {
		if ph.APIBase != "" && existingBases[ph.APIBase] {
			continue
		}
		p := ph // copy
		if err := stores.Providers.CreateProvider(ctx, &p); err != nil {
			slog.Debug("seed placeholder skipped (may already exist)", "name", ph.Name, "error", err)
			continue
		}
		seeded++
	}

	if seeded > 0 {
		slog.Info("seeded placeholder providers", "count", seeded)
	}
	return nil
}
