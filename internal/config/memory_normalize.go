package config

import "encoding/json"

// NormalizeMemoryConfig sanitizes per-agent memory config before persistence.
// It intentionally removes stale nested dreaming fields when Dreaming is
// disabled so old overrides cannot survive a toggle-off + save cycle.
func NormalizeMemoryConfig(mc *MemoryConfig) *MemoryConfig {
	if mc == nil {
		return nil
	}
	out := *mc
	if out.Dreaming != nil && out.Dreaming.Enabled != nil && !*out.Dreaming.Enabled {
		disabled := false
		out.Dreaming = &DreamingConfig{
			Enabled:    &disabled,
			DebounceMs: 0,
			Threshold:  0,
			VerboseLog: nil,
		}
	}
	return &out
}

// NormalizeMemoryConfigJSON parses and normalizes raw memory_config JSON before persistence.
// Invalid JSON is returned unchanged so callers can preserve existing validation behavior.
func NormalizeMemoryConfigJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var mc MemoryConfig
	if err := json.Unmarshal(raw, &mc); err != nil {
		return raw
	}
	normalized := NormalizeMemoryConfig(&mc)
	if normalized == nil {
		return nil
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return raw
	}
	return data
}
