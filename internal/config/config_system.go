package config

import (
	"encoding/json"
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
}
