package config

import (
	"bytes"
	"encoding/json"
)

var (
	jsonNullObject = []byte("{}")
	jsonNullValue  = []byte("null")
)

// NormalizeContextPruningConfig sanitizes per-agent context pruning config
// before persistence/consumption. Legacy rows that stored a partial object
// without mode are normalized to cache-ttl, which is the only supported
// enabled mode.
func NormalizeContextPruningConfig(cfg *ContextPruningConfig) *ContextPruningConfig {
	if cfg == nil {
		return nil
	}
	out := *cfg
	if isEmptyContextPruningConfig(&out) {
		return nil
	}
	if out.Mode == "" {
		out.Mode = "cache-ttl"
	}
	return &out
}

// NormalizeContextPruningJSON parses and normalizes raw context_pruning JSON
// before persistence. Invalid JSON is returned unchanged so callers preserve
// existing validation behavior.
func NormalizeContextPruningJSON(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, jsonNullValue) || bytes.Equal(trimmed, jsonNullObject) {
		return nil
	}
	var cfg ContextPruningConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return raw
	}
	normalized := NormalizeContextPruningConfig(&cfg)
	if normalized == nil {
		return nil
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return raw
	}
	return data
}

// ParseContextPruningJSON decodes raw context_pruning JSON into normalized
// config. Empty/null/objectless inputs return nil.
func ParseContextPruningJSON(raw json.RawMessage) *ContextPruningConfig {
	normalized := NormalizeContextPruningJSON(raw)
	if len(normalized) == 0 {
		return nil
	}
	var cfg ContextPruningConfig
	if err := json.Unmarshal(normalized, &cfg); err != nil {
		return nil
	}
	return &cfg
}

func isEmptyContextPruningConfig(cfg *ContextPruningConfig) bool {
	if cfg == nil {
		return true
	}
	return cfg.Mode == "" &&
		cfg.TTL == "" &&
		cfg.KeepLastAssistants == 0 &&
		cfg.SoftTrimRatio == 0 &&
		cfg.HardClearRatio == 0 &&
		cfg.MinPrunableToolChars == 0 &&
		cfg.SoftTrim == nil &&
		cfg.HardClear == nil
}
