package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

var providerModelsHTTPClient = &http.Client{Timeout: 12 * time.Second}

var providerModelsRetryConfig = providers.RetryConfig{
	Attempts: 3,
	MinDelay: 250 * time.Millisecond,
	MaxDelay: 2 * time.Second,
	Jitter:   0.1,
}

func doProviderModelsRequest(ctx context.Context, req *http.Request, target any) error {
	resp, err := providers.RetryDo[*http.Response](ctx, providerModelsRetryConfig, func() (*http.Response, error) {
		resp, err := providerModelsHTTPClient.Do(req.Clone(ctx))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			retryAfter := providers.ParseRetryAfter(resp.Header.Get("Retry-After"))
			_ = resp.Body.Close()
			return nil, &providers.HTTPError{Status: resp.StatusCode, Body: string(body), RetryAfter: retryAfter}
		}
		return resp, nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Read body first to provide better error messages
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024)) // 10MB limit
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if err := json.Unmarshal(body, target); err != nil {
		// Check if response looks like HTML (common for error pages)
		bodyStr := string(body)
		if len(bodyStr) > 0 && (bodyStr[0] == '<' || strings.HasPrefix(bodyStr, "<!DOCTYPE")) {
			return fmt.Errorf("received HTML response instead of JSON (likely an error page), status: %d", resp.StatusCode)
		}
		return fmt.Errorf("failed to decode provider response: %w (body preview: %s)", err, truncateString(bodyStr, 200))
	}
	return nil
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// fetchAnthropicModels calls the Anthropic models API.
// Note: Anthropic does not provide a public /v1/models endpoint,
// so we return a hardcoded list of known models.
func fetchAnthropicModels(ctx context.Context, apiKey, apiBase string) ([]ModelInfo, error) {
	// Anthropic doesn't support listing models via API
	// Return a curated list of current Claude models
	return []ModelInfo{
		{ID: "claude-3-5-sonnet-20241022", Name: "Claude 3.5 Sonnet"},
		{ID: "claude-3-5-sonnet-20240620", Name: "Claude 3.5 Sonnet (June)"},
		{ID: "claude-3-5-haiku-20241022", Name: "Claude 3.5 Haiku"},
		{ID: "claude-3-opus-20240229", Name: "Claude 3 Opus"},
		{ID: "claude-3-sonnet-20240229", Name: "Claude 3 Sonnet"},
		{ID: "claude-3-haiku-20240307", Name: "Claude 3 Haiku"},
	}, nil
}

// fetchGeminiModels calls the Google Gemini models API.
// Gemini uses a different format: GET /v1beta/models?key=API_KEY
func fetchGeminiModels(ctx context.Context, apiKey string) ([]ModelInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://generativelanguage.googleapis.com/v1beta/models?key="+apiKey, nil)
	if err != nil {
		return nil, err
	}

	var result struct {
		Models []struct {
			Name        string `json:"name"`        // e.g. "models/gemini-2.0-flash"
			DisplayName string `json:"displayName"` // e.g. "Gemini 2.0 Flash"
		} `json:"models"`
	}
	if err := doProviderModelsRequest(ctx, req, &result); err != nil {
		return nil, fmt.Errorf("gemini API request failed: %w", err)
	}

	models := make([]ModelInfo, 0, len(result.Models))
	for _, m := range result.Models {
		// Strip "models/" prefix to get the usable model ID
		id := strings.TrimPrefix(m.Name, "models/")
		models = append(models, ModelInfo{ID: id, Name: m.DisplayName})
	}
	return models, nil
}

// fetchOpenAIModels calls an OpenAI-compatible /models endpoint.
func fetchOpenAIModels(ctx context.Context, apiBase, apiKey string) ([]ModelInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", openAIModelsEndpoint(apiBase), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	var result struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := doProviderModelsRequest(ctx, req, &result); err != nil {
		return nil, fmt.Errorf("provider API request failed: %w", err)
	}

	models := make([]ModelInfo, 0, len(result.Data))
	for _, m := range result.Data {
		models = append(models, ModelInfo{ID: m.ID, Name: m.ID})
	}
	return models, nil
}

func openAIModelsEndpoint(apiBase string) string {
	base := strings.TrimRight(apiBase, "/")
	lower := strings.ToLower(base)

	switch {
	case strings.HasSuffix(lower, "/v1/models"), strings.HasSuffix(lower, "/models"):
		return base
	case strings.HasSuffix(lower, "/v1/chat/completions"):
		return strings.TrimSuffix(base, "/chat/completions") + "/models"
	case strings.HasSuffix(lower, "/chat/completions"):
		return strings.TrimSuffix(base, "/chat/completions") + "/models"
	case strings.HasSuffix(lower, "/v1/responses"):
		return strings.TrimSuffix(base, "/responses") + "/models"
	case strings.HasSuffix(lower, "/responses"):
		return strings.TrimSuffix(base, "/responses") + "/models"
	case strings.HasSuffix(lower, "/v1"):
		return base + "/models"
	default:
		return base + "/v1/models"
	}
}

// fetchOllamaModels calls Ollama's native /api/tags endpoint to get model metadata
// including parameter size, quantization level, and model family.
// The api_base may include a /v1 suffix (from issue #654 normalization) — strip it
// before appending /api/tags since /api/tags lives at the root, not under /v1.
func (h *ProvidersHandler) fetchOllamaModels(ctx context.Context, apiBase, apiKey string) ([]ModelInfo, error) {
	// Strip /v1 suffix if present, then trim trailing slash.
	base := strings.TrimRight(strings.TrimSuffix(strings.TrimRight(apiBase, "/"), "/v1"), "/")
	url := config.DockerLocalhost(base + "/api/tags")

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	var result struct {
		Models []struct {
			Name    string `json:"name"`
			Details struct {
				Family            string `json:"family"`
				ParameterSize     string `json:"parameter_size"`
				QuantizationLevel string `json:"quantization_level"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := doProviderModelsRequest(ctx, req, &result); err != nil {
		return nil, fmt.Errorf("ollama /api/tags request failed: %w", err)
	}

	models := make([]ModelInfo, 0, len(result.Models))
	for _, m := range result.Models {
		// Build a human-readable display name: "family paramSize quantLevel" e.g. "gemma4 8.0B Q4_K_M"
		var parts []string
		if m.Details.Family != "" {
			parts = append(parts, m.Details.Family)
		}
		if m.Details.ParameterSize != "" {
			parts = append(parts, m.Details.ParameterSize)
		}
		if m.Details.QuantizationLevel != "" {
			parts = append(parts, m.Details.QuantizationLevel)
		}
		name := m.Name
		if len(parts) > 0 {
			name = strings.Join(parts, " ")
		}
		models = append(models, ModelInfo{ID: m.Name, Name: name})
	}
	return models, nil
}
