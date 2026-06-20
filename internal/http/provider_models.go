package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// ModelInfo is a normalized model entry returned by the list-models endpoint.
type ModelInfo struct {
	ID        string                         `json:"id"`
	Name      string                         `json:"name,omitempty"`
	Reasoning *providers.ReasoningCapability `json:"reasoning,omitempty"`
}

type ProviderModelsResponse struct {
	Models            []ModelInfo                    `json:"models"`
	ReasoningDefaults *store.ProviderReasoningConfig `json:"reasoning_defaults,omitempty"`
}

// handleListProviderModels proxies to the upstream provider API to list
// available models for the given provider.
//
//	GET /v1/providers/{id}/models
func (h *ProvidersHandler) handleListProviderModels(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgInvalidID, "provider")})
		return
	}

	p, err := h.store.GetProvider(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": i18n.T(locale, i18n.MsgNotFound, "provider", id.String())})
		return
	}

	respond := func(models []ModelInfo) {
		writeJSON(w, http.StatusOK, ProviderModelsResponse{
			Models:            models,
			ReasoningDefaults: reasoningDefaultsForModels(p.Settings, models),
		})
	}

	var models []ModelInfo

	switch p.ProviderType {
	case store.ProviderClaudeCLI:
		respond(claudeCLIModels())
		return
	case store.ProviderChatGPTOAuth:
		respond(chatGPTOAuthModels())
		return
	case store.ProviderACP:
		respond(acpModels())
		return
	case store.ProviderBailian:
		respond(bailianModels())
		return
	case store.ProviderDashScope:
		respond(dashScopeModels())
		return
	case store.ProviderMiniMax:
		respond(minimaxModels())
		return
	}

	if p.ProviderType == store.ProviderOllama || p.ProviderType == store.ProviderOllamaCloud {
		if p.ProviderType == store.ProviderOllamaCloud && p.APIKey == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgRequired, "API key")})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		apiBase := h.resolveAPIBase(p)
		if apiBase == "" {
			apiBase = "http://localhost:11434"
		}
		models, err = h.fetchOllamaModels(ctx, apiBase, p.APIKey)
		if err != nil {
			slog.Warn("providers.models.ollama", "provider", p.Name, "error", err)
			respond([]ModelInfo{})
			return
		}
		respond(withReasoningCapabilities(models))
		return
	}

	if p.APIKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgRequired, "API key")})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch p.ProviderType {
	case store.ProviderAnthropicNative:
		models, err = fetchAnthropicModels(ctx, p.APIKey, h.resolveAPIBase(p))
	case store.ProviderGeminiNative:
		models, err = fetchGeminiModels(ctx, p.APIKey)
	default:
		apiBase := strings.TrimRight(h.resolveAPIBase(p), "/")
		if apiBase == "" {
			apiBase = "https://api.openai.com/v1"
		}
		models, err = fetchOpenAIModels(ctx, apiBase, p.APIKey)
	}

	if err != nil {
		slog.Warn("providers.models", "provider", p.Name, "error", err)
		// Return empty list instead of error — provider may not support /models
		respond([]ModelInfo{})
		return
	}

	respond(withReasoningCapabilities(models))
}

func reasoningDefaultsForModels(
	settings []byte,
	models []ModelInfo,
) *store.ProviderReasoningConfig {
	if len(models) == 0 {
		return nil
	}
	for _, model := range models {
		if model.Reasoning != nil {
			return store.ParseProviderReasoningConfig(settings)
		}
	}
	return nil
}

func withReasoningCapabilities(models []ModelInfo) []ModelInfo {
	result := make([]ModelInfo, 0, len(models))
	for _, model := range models {
		next := model
		next.Reasoning = providers.LookupReasoningCapability(model.ID)
		result = append(result, next)
	}
	return result
}
