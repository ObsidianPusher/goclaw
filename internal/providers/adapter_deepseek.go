package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/time/rate"
)

// DeepSeekAdapter implements ProviderAdapter for DeepSeek API.
// Delegates to DeepSeekProvider for reasoning_content handling.
type DeepSeekAdapter struct {
	provider *DeepSeekProvider
	limiter  *rate.Limiter // DeepSeek API rate limit: 60 RPM = 1 RPS
}

// NewDeepSeekAdapter creates an adapter from ProviderConfig.
func NewDeepSeekAdapter(cfg ProviderConfig) (ProviderAdapter, error) {
	p := NewDeepSeekProvider(cfg.Name, cfg.APIKey, cfg.BaseURL, cfg.Model)
	// DeepSeek API rate limit: 60 requests per minute = 1 request per second
	limiter := rate.NewLimiter(1.0, 1) // 1 RPS with burst of 1
	return &DeepSeekAdapter{provider: p, limiter: limiter}, nil
}

func (a *DeepSeekAdapter) Name() string { return "deepseek" }

func (a *DeepSeekAdapter) Capabilities() ProviderCapabilities {
	return a.provider.Capabilities()
}

// ToRequest converts ChatRequest to DeepSeek API JSON + headers.
func (a *DeepSeekAdapter) ToRequest(req ChatRequest) ([]byte, http.Header, error) {
	// Apply rate limiting before making request
	ctx := context.Background()
	if err := a.limiter.Wait(ctx); err != nil {
		return nil, nil, fmt.Errorf("deepseek rate limit: %w", err)
	}

	stream := true
	if v, ok := req.Options["stream"].(bool); ok {
		stream = v
	}

	model := a.provider.resolveModel(req.Model)
	body := a.provider.buildRequestBody(model, req, stream)

	data, err := json.Marshal(body)
	if err != nil {
		return nil, nil, fmt.Errorf("deepseek adapter: marshal: %w", err)
	}

	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	h.Set("Authorization", "Bearer "+a.provider.apiKey)

	return data, h, nil
}

// FromResponse parses DeepSeek response JSON into ChatResponse.
func (a *DeepSeekAdapter) FromResponse(data []byte) (*ChatResponse, error) {
	var resp deepseekResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("deepseek adapter: decode: %w", err)
	}
	return a.provider.parseResponse(&resp), nil
}

// FromStreamChunk parses a single DeepSeek SSE data payload.
func (a *DeepSeekAdapter) FromStreamChunk(data []byte) (*StreamChunk, error) {
	if string(data) == "[DONE]" {
		return &StreamChunk{Done: true}, nil
	}

	var chunk deepseekStreamChunk
	if err := json.Unmarshal(data, &chunk); err != nil {
		return nil, nil
	}

	if len(chunk.Choices) == 0 {
		return nil, nil
	}

	delta := chunk.Choices[0].Delta
	sc := &StreamChunk{}
	hasContent := false

	// Reasoning content (thinking)
	if delta.ReasoningContent != "" || delta.Reasoning != "" {
		sc.Thinking = delta.ReasoningContent
		if sc.Thinking == "" {
			sc.Thinking = delta.Reasoning
		}
		hasContent = true
	}

	// Text content
	if delta.Content != "" {
		sc.Content = delta.Content
		hasContent = true
	}

	// Tool calls - streaming chunks are handled by provider's ChatStream
	// Just signal that we have content
	if len(delta.ToolCalls) > 0 {
		hasContent = true
	}

	if !hasContent {
		return nil, nil
	}
	return sc, nil
}
