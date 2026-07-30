package cmd

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/nextlevelbuilder/goclaw/internal/edition"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
)

// builtinToolSeedData returns the canonical list of built-in tools to seed into the database.
// Seed preserves user-customized enabled/settings values across upgrades.
func builtinToolSeedData() []store.BuiltinToolDef {
	defs := make([]store.BuiltinToolDef, 0, len(tools.BuiltinToolSeedDescriptors()))
	for _, desc := range tools.BuiltinToolSeedDescriptors() {
		def := store.BuiltinToolDef{
			Name:        desc.Name,
			DisplayName: desc.DisplayName,
			Description: desc.Description,
			Category:    desc.Category,
			Enabled:     builtinToolDefaultEnabled(desc.Name),
			Requires:    append([]string(nil), desc.Requires...),
			Metadata:    desc.MetadataJSON(),
		}
		if settings, ok := builtinToolDefaultSettings(desc.Name); ok {
			def.Settings = settings
		}
		defs = append(defs, def)
	}

	// Lite edition: keep publish_skill available, hide only self-management tools.
	if !edition.Current().TeamFullMode {
		liteHidden := map[string]bool{"skill_manage": true}
		filtered := defs[:0]
		for _, d := range defs {
			if !liteHidden[d.Name] {
				filtered = append(filtered, d)
			}
		}
		return filtered
	}
	return defs
}

func builtinToolDefaultEnabled(name string) bool {
	switch name {
	case "read_image", "read_document", "create_image", "read_audio", "read_video", "create_video", "create_audio":
		return false
	default:
		return true
	}
}

func builtinToolDefaultSettings(name string) (json.RawMessage, bool) {
	switch name {
	case "web_fetch":
		return json.RawMessage(`{"extractors":[{"name":"defuddle","enabled":true,"base_url":"https://fetch.goclaw.sh/","max_retries":2},{"name":"html-to-markdown","enabled":true}]}`), true
	case "knowledge_graph_search":
		return json.RawMessage(`{"extract_on_memory_write":false,"extraction_provider":"","extraction_model":"","min_confidence":0.75}`), true
	default:
		return nil, false
	}
}

// seedBuiltinTools seeds built-in tool definitions into the database.
// Idempotent: preserves user-customized enabled/settings on conflict.
func seedBuiltinTools(ctx context.Context, bts store.BuiltinToolStore) {
	seeds := builtinToolSeedData()
	if err := bts.Seed(ctx, seeds); err != nil {
		slog.Error("failed to seed builtin tools", "error", err)
		return
	}
	slog.Info("builtin tools seeded", "count", len(seeds))
}

// mediaToolNames lists media tools whose settings should use chain format.
var mediaToolNames = map[string]bool{
	"read_image": true, "read_document": true, "create_image": true,
	"read_audio": true, "read_video": true, "create_video": true, "create_audio": true,
}

// migrateBuiltinToolSettings converts legacy flat settings {"provider":"X","model":"Y"}
// to chain format {"providers":[...]} in the database. Runs once at startup.
func migrateBuiltinToolSettings(ctx context.Context, bts store.BuiltinToolStore) {
	all, err := bts.List(ctx)
	if err != nil {
		slog.Warn("builtin_tools: failed to list for migration", "error", err)
		return
	}

	var migrated int
	for _, t := range all {
		if !mediaToolNames[t.Name] {
			continue
		}
		if len(t.Settings) == 0 || string(t.Settings) == "{}" {
			continue
		}

		// Detect legacy flat format: has "provider" key but no "providers" key
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(t.Settings, &raw); err != nil {
			continue
		}
		if _, hasProviders := raw["providers"]; hasProviders {
			continue // already chain format
		}
		if _, hasProvider := raw["provider"]; !hasProvider {
			continue // neither format, skip
		}

		// Parse legacy flat fields
		var flat struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		}
		if err := json.Unmarshal(t.Settings, &flat); err != nil || flat.Provider == "" {
			continue
		}

		// Convert to chain format
		chain := map[string]any{
			"providers": []map[string]any{{
				"provider":    flat.Provider,
				"model":       flat.Model,
				"enabled":     true,
				"timeout":     120,
				"max_retries": 2,
			}},
		}
		newSettings, err := json.Marshal(chain)
		if err != nil {
			continue
		}

		if err := bts.Update(ctx, t.Name, map[string]any{"settings": json.RawMessage(newSettings)}); err != nil {
			slog.Warn("builtin_tools: failed to migrate settings", "tool", t.Name, "error", err)
			continue
		}
		migrated++
	}

	if migrated > 0 {
		slog.Info("builtin_tools: migrated legacy settings to chain format", "count", migrated)
	}
}

// backfillWebFetchSettings ensures the web_fetch tool has extractor chain settings.
// Existing deployments may have a web_fetch row with null/empty settings from a prior seed.
// This backfills the default chain so Defuddle is available out of the box.
func backfillWebFetchSettings(ctx context.Context, bts store.BuiltinToolStore) {
	t, err := bts.Get(ctx, "web_fetch")
	if err != nil || t == nil {
		return // not seeded yet, will be populated by next seed
	}
	if len(t.Settings) > 0 && string(t.Settings) != "{}" && string(t.Settings) != "null" {
		return // already has settings, don't overwrite
	}
	defaultSettings := json.RawMessage(`{"extractors":[{"name":"defuddle","enabled":true,"base_url":"https://fetch.goclaw.sh/","max_retries":2},{"name":"html-to-markdown","enabled":true}]}`)
	if err := bts.Update(ctx, "web_fetch", map[string]any{"settings": defaultSettings}); err != nil {
		slog.Warn("builtin_tools: failed to backfill web_fetch settings", "error", err)
		return
	}
	slog.Info("builtin_tools: backfilled web_fetch extractor chain settings")
}

// applyBuiltinToolDisables unregisters disabled builtin tools from the registry.
// Called at startup and on cache invalidation.
func applyBuiltinToolDisables(ctx context.Context, bts store.BuiltinToolStore, toolsReg *tools.Registry) {
	all, err := bts.List(ctx)
	if err != nil {
		slog.Warn("failed to list builtin tools for disable check", "error", err)
		return
	}

	var disabledCount, enabledCount int
	for _, t := range all {
		if !t.Enabled {
			toolsReg.Disable(t.Name)
			disabledCount++
		} else {
			toolsReg.Enable(t.Name)
			enabledCount++
		}
	}
	if disabledCount > 0 {
		slog.Info("builtin tools updated", "disabled", disabledCount, "enabled", enabledCount)
	}
}
