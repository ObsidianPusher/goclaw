package config

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// ApplySystemConfigs overlays system_configs DB values onto the in-memory config.
// Called after startup seed and after config.apply/patch to keep cfg.* in sync with DB.
// Follows the same pattern as ApplyDBSecrets — non-empty DB values override config.json values.
// Keys must match those in cmd/gateway_system_config_sync.go seedConfigForContext().
func (c *Config) ApplySystemConfigs(configs map[string]string) {
	str := func(key string, dst *string) {
		if v, ok := configs[key]; ok && v != "" {
			*dst = v
		}
	}
	integer := func(key string, dst *int) {
		if v, ok := configs[key]; ok && v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				*dst = n
			}
		}
	}
	boolean := func(key string, dst **bool) {
		if v, ok := configs[key]; ok && v != "" {
			b := v == "true" || v == "1"
			*dst = &b
		}
	}
	get := func(key string) string {
		return configs[key]
	}

	// Agent defaults
	str("agent.default_provider", &c.Agents.Defaults.Provider)
	str("agent.default_model", &c.Agents.Defaults.Model)
	integer("agent.context_window", &c.Agents.Defaults.ContextWindow)
	integer("agent.max_tool_iterations", &c.Agents.Defaults.MaxToolIterations)

	// Gateway behavior
	integer("gateway.rate_limit_rpm", &c.Gateway.RateLimitRPM)
	integer("gateway.max_message_chars", &c.Gateway.MaxMessageChars)
	str("gateway.injection_action", &c.Gateway.InjectionAction)
	integer("gateway.inbound_debounce_ms", &c.Gateway.InboundDebounceMs)
	boolean("gateway.block_reply", &c.Gateway.BlockReply)
	boolean("gateway.tool_status", &c.Gateway.ToolStatus)
	integer("gateway.task_recovery_interval_sec", &c.Gateway.TaskRecoveryIntervalSec)
	integer("runtime.memory_limit_mb", &c.Runtime.MemoryLimitMB)
	str("backup.output_dir", &c.Backup.OutputDir)
	integer("backup.interval_minutes", &c.Backup.IntervalMinutes)

	// Shared system LLM config overlays the legacy per-feature provider/model keys.
	sharedProvider := get("llm.provider")
	sharedModel := get("llm.model")
	if sharedProvider != "" {
		c.Gateway.BackgroundProvider = sharedProvider
		c.Gateway.BackgroundModel = sharedModel
	} else {
		str("background.provider", &c.Gateway.BackgroundProvider)
		str("background.model", &c.Gateway.BackgroundModel)
	}

	// Tools
	str("tools.profile", &c.Tools.Profile)
	integer("tools.rate_limit_per_hour", &c.Tools.RateLimitPerHour)
	boolean("tools.scrub_credentials", &c.Tools.ScrubCredentials)

	// TTS
	str("tts.provider", &c.Tts.Provider)
	str("tts.auto", &c.Tts.Auto)
	str("tts.mode", &c.Tts.Mode)
	integer("tts.max_length", &c.Tts.MaxLength)

	// Cron
	integer("cron.max_retries", &c.Cron.MaxRetries)
	str("cron.default_timezone", &c.Cron.DefaultTimezone)

	// Pending message compaction
	if _, ok := configs["compaction.threshold"]; ok || configs["compaction.keep_recent"] != "" || configs["compaction.max_tokens"] != "" || configs["compaction.provider"] != "" || configs["compaction.model"] != "" || sharedProvider != "" {
		if c.Channels.PendingCompaction == nil {
			c.Channels.PendingCompaction = &PendingCompactionConfig{}
		}
		pc := c.Channels.PendingCompaction
		integer("compaction.threshold", &pc.Threshold)
		integer("compaction.keep_recent", &pc.KeepRecent)
		integer("compaction.max_tokens", &pc.MaxTokens)
		if sharedProvider != "" {
			pc.Provider = sharedProvider
			pc.Model = sharedModel
		} else {
			str("compaction.provider", &pc.Provider)
			str("compaction.model", &pc.Model)
		}
	}

	// Allowed paths (JSON array)
	if v, ok := configs["allowed_paths"]; ok && v != "" {
		var paths []string
		if err := json.Unmarshal([]byte(v), &paths); err == nil {
			c.Agents.Defaults.AllowedPaths = paths
		}
	}

	compaction, pruning := ResolveAgentContextSystemConfigs(
		c.Agents.Defaults.Compaction,
		c.Agents.Defaults.ContextPruning,
		configs,
	)
	c.Agents.Defaults.Compaction = compaction
	c.Agents.Defaults.ContextPruning = pruning
}

// ResolveAgentContextSystemConfigs overlays tenant-scoped system_configs values on
// top of the current global agent context compaction/pruning settings.
func ResolveAgentContextSystemConfigs(
	baseCompaction *CompactionConfig,
	basePruning *ContextPruningConfig,
	configs map[string]string,
) (*CompactionConfig, *ContextPruningConfig) {
	cloneCompaction := func(src *CompactionConfig) *CompactionConfig {
		if src == nil {
			return nil
		}
		out := *src
		if src.MemoryFlush != nil {
			mf := *src.MemoryFlush
			out.MemoryFlush = &mf
		}
		return &out
	}
	clonePruning := func(src *ContextPruningConfig) *ContextPruningConfig {
		if src == nil {
			return nil
		}
		out := *src
		if src.SoftTrim != nil {
			soft := *src.SoftTrim
			out.SoftTrim = &soft
		}
		if src.HardClear != nil {
			hard := *src.HardClear
			out.HardClear = &hard
		}
		return &out
	}
	hasAny := func(keys ...string) bool {
		for _, key := range keys {
			if v, ok := configs[key]; ok && v != "" {
				return true
			}
		}
		return false
	}
	mustCompaction := func(cfg **CompactionConfig) *CompactionConfig {
		if *cfg == nil {
			*cfg = &CompactionConfig{}
		}
		return *cfg
	}
	mustPruning := func(cfg **ContextPruningConfig) *ContextPruningConfig {
		if *cfg == nil {
			*cfg = &ContextPruningConfig{}
		}
		return *cfg
	}
	intoInt := func(key string, dst *int) {
		if v, ok := configs[key]; ok && v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				*dst = n
			}
		}
	}
	intoFloat := func(key string, dst *float64) {
		if v, ok := configs[key]; ok && v != "" {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				*dst = n
			}
		}
	}
	intoString := func(key string, dst *string) {
		if v, ok := configs[key]; ok && v != "" {
			*dst = v
		}
	}
	intoBool := func(key string, dst **bool) {
		if v, ok := configs[key]; ok && v != "" {
			b := v == "true" || v == "1"
			*dst = &b
		}
	}

	compaction := cloneCompaction(baseCompaction)
	pruning := clonePruning(basePruning)

	if hasAny(
		"agent.compaction.reserve_tokens_floor",
		"agent.compaction.max_history_share",
		"agent.compaction.keep_last_messages",
		"agent.compaction.memory_flush_enabled",
		"agent.compaction.memory_flush_soft_threshold_tokens",
		"agent.compaction.memory_flush_prompt",
		"agent.compaction.memory_flush_system_prompt",
	) {
		cfg := mustCompaction(&compaction)
		intoInt("agent.compaction.reserve_tokens_floor", &cfg.ReserveTokensFloor)
		intoFloat("agent.compaction.max_history_share", &cfg.MaxHistoryShare)
		intoInt("agent.compaction.keep_last_messages", &cfg.KeepLastMessages)
		if hasAny(
			"agent.compaction.memory_flush_enabled",
			"agent.compaction.memory_flush_soft_threshold_tokens",
			"agent.compaction.memory_flush_prompt",
			"agent.compaction.memory_flush_system_prompt",
		) {
			if cfg.MemoryFlush == nil {
				cfg.MemoryFlush = &MemoryFlushConfig{}
			}
			intoBool("agent.compaction.memory_flush_enabled", &cfg.MemoryFlush.Enabled)
			intoInt("agent.compaction.memory_flush_soft_threshold_tokens", &cfg.MemoryFlush.SoftThresholdTokens)
			intoString("agent.compaction.memory_flush_prompt", &cfg.MemoryFlush.Prompt)
			intoString("agent.compaction.memory_flush_system_prompt", &cfg.MemoryFlush.SystemPrompt)
		}
	}

	if hasAny(
		"agent.context_pruning.mode",
		"agent.context_pruning.ttl",
		"agent.context_pruning.keep_last_assistants",
		"agent.context_pruning.soft_trim_ratio",
		"agent.context_pruning.hard_clear_ratio",
		"agent.context_pruning.min_prunable_tool_chars",
		"agent.context_pruning.soft_trim_max_chars",
		"agent.context_pruning.soft_trim_head_chars",
		"agent.context_pruning.soft_trim_tail_chars",
		"agent.context_pruning.hard_clear_enabled",
		"agent.context_pruning.hard_clear_placeholder",
	) {
		cfg := mustPruning(&pruning)
		intoString("agent.context_pruning.mode", &cfg.Mode)
		intoString("agent.context_pruning.ttl", &cfg.TTL)
		intoInt("agent.context_pruning.keep_last_assistants", &cfg.KeepLastAssistants)
		intoFloat("agent.context_pruning.soft_trim_ratio", &cfg.SoftTrimRatio)
		intoFloat("agent.context_pruning.hard_clear_ratio", &cfg.HardClearRatio)
		intoInt("agent.context_pruning.min_prunable_tool_chars", &cfg.MinPrunableToolChars)
		if hasAny(
			"agent.context_pruning.soft_trim_max_chars",
			"agent.context_pruning.soft_trim_head_chars",
			"agent.context_pruning.soft_trim_tail_chars",
		) {
			if cfg.SoftTrim == nil {
				cfg.SoftTrim = &ContextPruningSoftTrim{}
			}
			intoInt("agent.context_pruning.soft_trim_max_chars", &cfg.SoftTrim.MaxChars)
			intoInt("agent.context_pruning.soft_trim_head_chars", &cfg.SoftTrim.HeadChars)
			intoInt("agent.context_pruning.soft_trim_tail_chars", &cfg.SoftTrim.TailChars)
		}
		if hasAny(
			"agent.context_pruning.hard_clear_enabled",
			"agent.context_pruning.hard_clear_placeholder",
		) {
			if cfg.HardClear == nil {
				cfg.HardClear = &ContextPruningHardClear{}
			}
			intoBool("agent.context_pruning.hard_clear_enabled", &cfg.HardClear.Enabled)
			intoString("agent.context_pruning.hard_clear_placeholder", &cfg.HardClear.Placeholder)
		}
		pruning = NormalizeContextPruningConfig(cfg)
	}

	return compaction, pruning
}

func FormatSystemConfigFloat(val float64) string {
	return strconv.FormatFloat(val, 'f', -1, 64)
}

func ParseSystemConfigFloatPercent(input string) (float64, error) {
	v, err := strconv.ParseFloat(input, 64)
	if err != nil {
		return 0, err
	}
	if v < 0 || v > 100 {
		return 0, fmt.Errorf("percent out of range")
	}
	return v / 100, nil
}
