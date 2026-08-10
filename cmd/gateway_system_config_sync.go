package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// syncSystemConfigs upserts non-secret config values into the system_configs table.
// Seeds per-tenant entries for all known tenants using real tenant IDs.
// When onlyMissing is true, existing keys are preserved (used at startup).
// When onlyMissing is false, all keys are upserted (used after config.apply/patch).
func syncSystemConfigs(sc store.SystemConfigStore, ts store.TenantStore, cfg *config.Config, onlyMissing bool) {
	if sc == nil {
		return
	}

	// Enumerate tenants and seed each one
	if ts != nil {
		tenants, err := ts.ListTenants(context.Background())
		if err != nil {
			slog.Warn("failed to list tenants for system config seed", "error", err)
			// Fall back to master tenant only
			masterCtx := store.WithTenantID(context.Background(), store.MasterTenantID)
			seedConfigForContext(masterCtx, sc, cfg, onlyMissing)
			return
		}

		if len(tenants) == 0 {
			// No tenants yet (fresh install before onboard) → seed master tenant
			masterCtx := store.WithTenantID(context.Background(), store.MasterTenantID)
			seedConfigForContext(masterCtx, sc, cfg, onlyMissing)
			return
		}

		for _, t := range tenants {
			tenantCtx := store.WithTenantID(context.Background(), t.ID)
			seedConfigForContext(tenantCtx, sc, cfg, onlyMissing)
		}
	} else {
		// No tenant store → seed master tenant
		masterCtx := store.WithTenantID(context.Background(), store.MasterTenantID)
		seedConfigForContext(masterCtx, sc, cfg, onlyMissing)
	}
}

// seedConfigForContext writes config keys for a specific tenant context.
func seedConfigForContext(ctx context.Context, sc store.SystemConfigStore, cfg *config.Config, onlyMissing bool) {
	var existing map[string]string
	if onlyMissing {
		var err error
		existing, err = sc.List(ctx)
		if err != nil {
			slog.Warn("failed to list system_configs for seed", "error", err)
			return
		}
	}

	set := func(key, val string) {
		if val == "" {
			return
		}
		if onlyMissing {
			if _, ok := existing[key]; ok {
				return
			}
		}
		if err := sc.Set(ctx, key, val); err != nil {
			slog.Warn("failed to sync system config", "key", key, "error", err)
		}
	}
	setInt := func(key string, val int) {
		if val != 0 {
			set(key, fmt.Sprintf("%d", val))
		}
	}
	setFloat := func(key string, val float64) {
		if val != 0 {
			set(key, config.FormatSystemConfigFloat(val))
		}
	}
	setBool := func(key string, val *bool) {
		if val != nil {
			set(key, fmt.Sprintf("%t", *val))
		}
	}

	sharedProvider := cfg.Gateway.BackgroundProvider
	sharedModel := cfg.Gateway.BackgroundModel
	if sharedProvider == "" && cfg.Channels.PendingCompaction != nil {
		sharedProvider = cfg.Channels.PendingCompaction.Provider
		sharedModel = cfg.Channels.PendingCompaction.Model
	}

	// Agent defaults
	set("agent.default_provider", cfg.Agents.Defaults.Provider)
	set("agent.default_model", cfg.Agents.Defaults.Model)
	setInt("agent.context_window", cfg.Agents.Defaults.ContextWindow)
	setInt("agent.max_tool_iterations", cfg.Agents.Defaults.MaxToolIterations)

	// Gateway behavior (host/port are infra — env/file only, not DB)
	setInt("gateway.rate_limit_rpm", cfg.Gateway.RateLimitRPM)
	setInt("gateway.max_message_chars", cfg.Gateway.MaxMessageChars)
	set("gateway.injection_action", cfg.Gateway.InjectionAction)
	setInt("gateway.inbound_debounce_ms", cfg.Gateway.InboundDebounceMs)
	setBool("gateway.block_reply", cfg.Gateway.BlockReply)
	setBool("gateway.tool_status", cfg.Gateway.ToolStatus)
	setInt("gateway.task_recovery_interval_sec", cfg.Gateway.TaskRecoveryIntervalSec)
	setInt("runtime.memory_limit_mb", cfg.Runtime.MemoryLimitMB)
	set("backup.output_dir", cfg.Backup.OutputDir)
	setInt("backup.interval_minutes", cfg.Backup.IntervalMinutes)

	// Shared system LLM
	set("llm.provider", sharedProvider)
	set("llm.model", sharedModel)

	// Background workers
	set("background.provider", cfg.Gateway.BackgroundProvider)
	set("background.model", cfg.Gateway.BackgroundModel)

	// Tools
	set("tools.profile", cfg.Tools.Profile)
	setInt("tools.rate_limit_per_hour", cfg.Tools.RateLimitPerHour)
	setBool("tools.scrub_credentials", cfg.Tools.ScrubCredentials)

	// TTS
	set("tts.provider", cfg.Tts.Provider)
	set("tts.auto", cfg.Tts.Auto)
	set("tts.mode", cfg.Tts.Mode)
	setInt("tts.max_length", cfg.Tts.MaxLength)

	// Cron
	setInt("cron.max_retries", cfg.Cron.MaxRetries)
	set("cron.default_timezone", cfg.Cron.DefaultTimezone)

	// Pending message compaction
	if pc := cfg.Channels.PendingCompaction; pc != nil {
		setInt("compaction.threshold", pc.Threshold)
		setInt("compaction.keep_recent", pc.KeepRecent)
		setInt("compaction.max_tokens", pc.MaxTokens)
		set("compaction.provider", pc.Provider)
		set("compaction.model", pc.Model)
	}

	// Agent session context compaction/pruning
	if cc := cfg.Agents.Defaults.Compaction; cc != nil {
		setInt("agent.compaction.reserve_tokens_floor", cc.ReserveTokensFloor)
		setFloat("agent.compaction.max_history_share", cc.MaxHistoryShare)
		setInt("agent.compaction.keep_last_messages", cc.KeepLastMessages)
		if cc.MemoryFlush != nil {
			setBool("agent.compaction.memory_flush_enabled", cc.MemoryFlush.Enabled)
			setInt("agent.compaction.memory_flush_soft_threshold_tokens", cc.MemoryFlush.SoftThresholdTokens)
			set("agent.compaction.memory_flush_prompt", cc.MemoryFlush.Prompt)
			set("agent.compaction.memory_flush_system_prompt", cc.MemoryFlush.SystemPrompt)
		}
	}
	if cp := cfg.Agents.Defaults.ContextPruning; cp != nil {
		set("agent.context_pruning.mode", cp.Mode)
		set("agent.context_pruning.ttl", cp.TTL)
		setInt("agent.context_pruning.keep_last_assistants", cp.KeepLastAssistants)
		setFloat("agent.context_pruning.soft_trim_ratio", cp.SoftTrimRatio)
		setFloat("agent.context_pruning.hard_clear_ratio", cp.HardClearRatio)
		setInt("agent.context_pruning.min_prunable_tool_chars", cp.MinPrunableToolChars)
		if cp.SoftTrim != nil {
			setInt("agent.context_pruning.soft_trim_max_chars", cp.SoftTrim.MaxChars)
			setInt("agent.context_pruning.soft_trim_head_chars", cp.SoftTrim.HeadChars)
			setInt("agent.context_pruning.soft_trim_tail_chars", cp.SoftTrim.TailChars)
		}
		if cp.HardClear != nil {
			setBool("agent.context_pruning.hard_clear_enabled", cp.HardClear.Enabled)
			set("agent.context_pruning.hard_clear_placeholder", cp.HardClear.Placeholder)
		}
	}

	// Allowed paths (tenant-scoped filesystem access beyond workspace)
	// Stored as JSON array, loaded per-tenant at request time.
	if len(cfg.Agents.Defaults.AllowedPaths) > 0 {
		if b, err := json.Marshal(cfg.Agents.Defaults.AllowedPaths); err == nil {
			set("allowed_paths", string(b))
		}
	}
}
