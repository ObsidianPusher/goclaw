package store

import "encoding/json"

// StripProviderWireSettings removes deprecated wire API settings from provider
// settings JSON. Unknown payloads are returned unchanged so other settings are
// preserved.
func StripProviderWireSettings(settings json.RawMessage) json.RawMessage {
	if len(settings) == 0 {
		return nil
	}
	var raw map[string]any
	if json.Unmarshal(settings, &raw) != nil {
		return settings
	}
	delete(raw, "wire_api")
	if len(raw) == 0 {
		return nil
	}
	cleaned, err := json.Marshal(raw)
	if err != nil {
		return settings
	}
	return cleaned
}
