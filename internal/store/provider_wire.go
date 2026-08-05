package store

import "encoding/json"

const (
	ProviderWireAPIChatCompletions = "chat_completions"
	ProviderWireAPIResponses       = "responses"
)

// ProviderWireSettings holds transport-level provider settings stored in
// provider.settings. These settings are intentionally generic so an
// openai_compat provider can opt into a different OpenAI wire protocol
// without introducing a new provider_type.
type ProviderWireSettings struct {
	WireAPI string `json:"wire_api,omitempty" db:"-"`
}

// ParseProviderWireSettings extracts transport settings from provider.settings.
// Returns nil when no supported wire settings are configured.
func ParseProviderWireSettings(settings json.RawMessage) *ProviderWireSettings {
	if len(settings) == 0 {
		return nil
	}
	var raw ProviderWireSettings
	if json.Unmarshal(settings, &raw) != nil {
		return nil
	}
	switch raw.WireAPI {
	case ProviderWireAPIResponses:
		return &ProviderWireSettings{WireAPI: ProviderWireAPIResponses}
	case "", ProviderWireAPIChatCompletions:
		return nil
	default:
		return nil
	}
}
