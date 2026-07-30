package providerresolve

import "strings"

const (
	SystemLLMProviderKey = "llm.provider"
	SystemLLMModelKey    = "llm.model"
)

// ResolveSharedProviderModel returns the shared system LLM provider/model when
// configured. If no shared provider is set, it falls back to the feature's
// legacy provider/model keys.
func ResolveSharedProviderModel(configs map[string]string, legacyProviderKey, legacyModelKey string) (string, string) {
	sharedProvider := strings.TrimSpace(configs[SystemLLMProviderKey])
	if sharedProvider != "" {
		return sharedProvider, strings.TrimSpace(configs[SystemLLMModelKey])
	}
	return strings.TrimSpace(configs[legacyProviderKey]), strings.TrimSpace(configs[legacyModelKey])
}
