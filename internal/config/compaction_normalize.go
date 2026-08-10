package config

import (
	"bytes"
	"encoding/json"
)

// NormalizeCompactionConfigJSON parses and normalizes raw compaction_config JSON
// before persistence. Empty/null/objectless inputs return nil so agent-level
// overrides can be cleared cleanly.
func NormalizeCompactionConfigJSON(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, jsonNullValue) || bytes.Equal(trimmed, jsonNullObject) {
		return nil
	}
	var cfg CompactionConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return raw
	}
	if isEmptyCompactionConfig(&cfg) {
		return nil
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return raw
	}
	return data
}

func isEmptyCompactionConfig(cfg *CompactionConfig) bool {
	if cfg == nil {
		return true
	}
	return cfg.ReserveTokensFloor == 0 &&
		cfg.MaxHistoryShare == 0 &&
		cfg.KeepLastMessages == 0 &&
		(cfg.MemoryFlush == nil || (cfg.MemoryFlush.Enabled == nil &&
			cfg.MemoryFlush.SoftThresholdTokens == 0 &&
			cfg.MemoryFlush.Prompt == "" &&
			cfg.MemoryFlush.SystemPrompt == ""))
}
