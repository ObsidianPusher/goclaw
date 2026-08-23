package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

// DeepSeekProvider implements Provider for DeepSeek API with proper reasoning_content handling.
// DeepSeek requires reasoning_content to be echoed back in tool use loops, similar to Anthropic's
// thinking blocks. Tool call IDs must match exactly between request and response.
type DeepSeekProvider struct {
	name         string
	apiKey       string
	apiBase      string
	defaultModel string
	client       *http.Client
	retryConfig  RetryConfig
	middlewares  RequestMiddleware
	registry     ModelRegistry
}

func NewDeepSeekProvider(name, apiKey, apiBase, defaultModel string) *DeepSeekProvider {
	if apiBase == "" {
		apiBase = "https://api.deepseek.com/v1"
	}
	apiBase = strings.TrimRight(apiBase, "/")
	if defaultModel == "" {
		defaultModel = "deepseek-chat"
	}

	return &DeepSeekProvider{
		name:         name,
		apiKey:       apiKey,
		apiBase:      apiBase,
		defaultModel: defaultModel,
		client:       NewDefaultHTTPClient(),
		retryConfig:  DefaultRetryConfig(),
		middlewares:  ComposeMiddlewares(FastModeMiddleware, ServiceTierMiddleware, CacheMiddleware),
	}
}

func (p *DeepSeekProvider) Name() string           { return p.name }
func (p *DeepSeekProvider) DefaultModel() string   { return p.defaultModel }
func (p *DeepSeekProvider) SupportsThinking() bool { return true }
func (p *DeepSeekProvider) APIKey() string         { return p.apiKey }
func (p *DeepSeekProvider) APIBase() string        { return p.apiBase }

func (p *DeepSeekProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		Streaming:        true,
		ToolCalling:      true,
		StreamWithTools:  true,
		Thinking:         true,
		Vision:           false,
		CacheControl:     false,
		MaxContextWindow: 64_000,
		TokenizerID:      "o200k_base",
	}
}

func (p *DeepSeekProvider) WithRegistry(r ModelRegistry) *DeepSeekProvider {
	p.registry = r
	return p
}

func (p *DeepSeekProvider) resolveModel(model string) string {
	if model == "" {
		return p.defaultModel
	}
	if p.registry != nil {
		_ = p.registry.Resolve("deepseek", model)
	}
	return model
}

func (p *DeepSeekProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	model := p.resolveModel(req.Model)
	body := p.buildRequestBody(model, req, false)
	body = ApplyMiddlewares(body, p.middlewares, p.middlewareConfig(model, req))

	chatFn := func() (*ChatResponse, error) {
		resp, err := p.doRequest(ctx, body)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()

		var dsResp deepseekResponse
		if err := json.NewDecoder(resp.Body).Decode(&dsResp); err != nil {
			return nil, fmt.Errorf("%s: decode response: %w", p.name, err)
		}

		return p.parseResponse(&dsResp), nil
	}

	resp, err := RetryDo(ctx, p.retryConfig, chatFn)
	if err != nil {
		if clamped := clampMaxTokensFromError(err, body); clamped {
			slog.Info("max_tokens clamped, retrying", "model", model, "limit", clampedLimit(body))
			resp, err = RetryDo(ctx, p.retryConfig, chatFn)
		}
	}

	// NOTE: Do NOT call suppressThinkingForFinalResponse here.
	// DeepSeek requires reasoning_content to be echoed back in conversation
	// history for ALL assistant messages when thinking mode is active.
	// Clearing resp.Thinking would cause HTTP 400 on subsequent requests.

	return resp, err
}

func (p *DeepSeekProvider) ChatStream(ctx context.Context, req ChatRequest, onChunk func(StreamChunk)) (*ChatResponse, error) {
	model := p.resolveModel(req.Model)
	stripThinking, _ := req.Options[OptStripThinking].(bool)
	body := p.buildRequestBody(model, req, true)
	body = ApplyMiddlewares(body, p.middlewares, p.middlewareConfig(model, req))

	streamFn := func() (*ChatResponse, error) {
		resp, err := p.doRequest(ctx, body)
		if err != nil {
			return nil, err
		}
		cb := NewCtxBody(ctx, resp.Body)
		defer cb.Close()

		result := &ChatResponse{FinishReason: "stop"}
		accumulators := make(map[int]*toolCallAccumulator)
		sawEvent := false

		sse := NewSSEScanner(cb)
		for sse.Next() {
			sawEvent = true
			data := sse.Data()

			var chunk deepseekStreamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}

			if chunk.Usage != nil {
				result.Usage = &Usage{
					PromptTokens:     chunk.Usage.PromptTokens,
					CompletionTokens: chunk.Usage.CompletionTokens,
					TotalTokens:      chunk.Usage.TotalTokens,
				}
				if chunk.Usage.PromptCacheHitTokens > 0 {
					result.Usage.CacheReadTokens = chunk.Usage.PromptCacheHitTokens
				}
			}

			if len(chunk.Choices) == 0 {
				continue
			}
			choice := chunk.Choices[0]

			// reasoning_content is canonical. Some OpenAI-compatible DeepSeek
			// gateways return the equivalent reasoning alias instead.
			reasoning := choice.Delta.ReasoningContent
			if reasoning == "" {
				reasoning = choice.Delta.Reasoning
			}
			if reasoning != "" {
				result.Thinking += reasoning
				if !stripThinking {
					onChunk(StreamChunk{Thinking: reasoning})
				}
			}

			if content := choice.Delta.Content; content != "" {
				result.Content += content
				onChunk(StreamChunk{Content: content})
			}

			// Tool calls streaming
			if len(choice.Delta.ToolCalls) > 0 {
				for _, tc := range choice.Delta.ToolCalls {
					idx := tc.Index
					acc, exists := accumulators[idx]
					if !exists {
						acc = &toolCallAccumulator{}
						accumulators[idx] = acc
					}
					if tc.ID != "" {
						acc.ID = tc.ID
					}
					if tc.Function.Name != "" {
						acc.Name = tc.Function.Name
					}
					if tc.Function.Arguments != "" {
						acc.rawArgs += tc.Function.Arguments
					}
				}
			}

			if choice.FinishReason != "" && choice.FinishReason != "null" {
				result.FinishReason = choice.FinishReason
			}
		}

		if err := sse.Err(); err != nil {
			if !sawEvent {
				return nil, MarkRetryable(fmt.Errorf("%s: stream read error before first event: %w", p.name, err))
			}
			return nil, fmt.Errorf("%s: stream read error: %w", p.name, err)
		}
		if !sawEvent {
			return nil, MarkRetryable(fmt.Errorf("%s: stream returned no events", p.name))
		}

		// Finalize tool calls
		for i := 0; i < len(accumulators); i++ {
			acc, ok := accumulators[i]
			if !ok {
				continue
			}
			var args map[string]any
			if acc.rawArgs != "" {
				if err := json.Unmarshal([]byte(acc.rawArgs), &args); err != nil {
					slog.Warn("deepseek: failed to parse tool call arguments", "error", err)
					args = map[string]any{"raw": acc.rawArgs}
				}
			}
			result.ToolCalls = append(result.ToolCalls, ToolCall{
				ID:        acc.ID,
				Name:      acc.Name,
				Arguments: args,
			})
		}

		if len(result.ToolCalls) > 0 {
			result.FinishReason = "tool_calls"
		}
		// NOTE: Do NOT clear result.Thinking here even when stripThinking is true.
		// DeepSeek requires reasoning_content to be echoed back in conversation
		// history for ALL assistant messages when thinking mode is active.
		// The thinking was already not streamed to the user (see above), but we
		// must preserve it in the result for history replay.

		onChunk(StreamChunk{Done: true})
		return result, nil
	}

	resp, err := RetryDo(ctx, p.retryConfig, streamFn)
	if err != nil {
		if clamped := clampMaxTokensFromError(err, body); clamped {
			slog.Info("max_tokens clamped, retrying", "model", model, "limit", clampedLimit(body))
			resp, err = RetryDo(ctx, p.retryConfig, streamFn)
		}
	}

	return resp, err
}

// buildRequestBody constructs the DeepSeek API request payload.
// Key differences from standard OpenAI:
// 1. Always include reasoning_content for assistant messages when present
// 2. Tool call IDs must be preserved exactly (no truncation)
func (p *DeepSeekProvider) buildRequestBody(model string, req ChatRequest, stream bool) map[string]any {
	// Normalize malformed transcripts before applying DeepSeek-specific recovery.
	inputMessages := normalizeMessagesForRequest(req.Messages)
	// DeepSeek validates that every assistant tool-call message created in
	// thinking mode includes the reasoning_content returned by the preceding
	// response. Old sessions and upstream-compatible gateways can contain a
	// tool-call turn without it. That reasoning cannot be reconstructed, so
	// replay the completed tool cycle as plain context instead of sending a
	// request DeepSeek will reject with HTTP 400.
	inputMessages = collapseDeepSeekToolCallsWithoutReasoning(inputMessages)

	msgs := make([]map[string]any, 0, len(inputMessages))
	for _, m := range inputMessages {
		msg := map[string]any{
			"role": m.Role,
		}

		// DeepSeek: always echo reasoning_content for assistant messages
		if m.Thinking != "" && m.Role == "assistant" {
			msg["reasoning_content"] = m.Thinking
		}

		// Content handling
		if m.Content != "" {
			msg["content"] = m.Content
		} else if len(m.ToolCalls) == 0 {
			msg["content"] = ""
		} else {
			msg["content"] = nil
		}

		// Tool calls: preserve exact IDs
		if len(m.ToolCalls) > 0 {
			toolCalls := make([]map[string]any, len(m.ToolCalls))
			for i, tc := range m.ToolCalls {
				argsJSON := encodeToolCallArguments(tc.Arguments)
				toolCalls[i] = map[string]any{
					"id":   tc.ID, // NO truncation for DeepSeek
					"type": "function",
					"function": map[string]any{
						"name":      tc.Name,
						"arguments": string(argsJSON),
					},
				}
			}
			msg["tool_calls"] = toolCalls
		}

		// Tool response: preserve exact tool_call_id
		if m.ToolCallID != "" {
			msg["tool_call_id"] = m.ToolCallID // NO truncation
		}

		msgs = append(msgs, msg)
	}

	// Strip trailing assistant message (prefill not supported)
	if len(msgs) > 0 {
		if role, _ := msgs[len(msgs)-1]["role"].(string); role == "assistant" {
			slog.Warn("deepseek: stripped trailing assistant message (unsupported prefill)", "model", model)
			msgs = msgs[:len(msgs)-1]
		}
	}

	body := map[string]any{
		"model":    model,
		"messages": msgs,
		"stream":   stream,
	}

	// Tools
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, len(req.Tools))
		for i, td := range req.Tools {
			tools[i] = map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        td.Function.Name,
					"description": td.Function.Description,
					"parameters":  td.Function.Parameters,
				},
			}
		}
		body["tools"] = tools
	}

	// Options
	if v, ok := req.Options[OptMaxTokens].(int); ok && v > 0 {
		body["max_tokens"] = v
	}
	if v, ok := req.Options[OptTemperature].(float64); ok {
		body["temperature"] = v
	}

	return body
}

func (p *DeepSeekProvider) parseResponse(resp *deepseekResponse) *ChatResponse {
	if len(resp.Choices) == 0 {
		return &ChatResponse{FinishReason: "stop"}
	}

	choice := resp.Choices[0]
	result := &ChatResponse{
		Content:      choice.Message.Content,
		Thinking:     choice.Message.ReasoningContent,
		FinishReason: choice.FinishReason,
	}
	if result.Thinking == "" {
		result.Thinking = choice.Message.Reasoning
	}

	if resp.Usage != nil {
		result.Usage = &Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		}
		if resp.Usage.PromptCacheHitTokens > 0 {
			result.Usage.CacheReadTokens = resp.Usage.PromptCacheHitTokens
		}
	}

	// Parse tool calls
	for _, tc := range choice.Message.ToolCalls {
		var args map[string]any
		if tc.Function.Arguments != "" {
			if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
				slog.Warn("deepseek: failed to parse tool arguments", "error", err)
				args = map[string]any{"raw": tc.Function.Arguments}
			}
		}
		result.ToolCalls = append(result.ToolCalls, ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: args,
		})
	}

	if len(result.ToolCalls) > 0 {
		result.FinishReason = "tool_calls"
	}

	return result
}

func (p *DeepSeekProvider) doRequest(ctx context.Context, body map[string]any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("%s: marshal request: %w", p.name, err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.apiBase+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: create request: %w", p.name, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%s: request failed: %w", p.name, err)
	}
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		retryAfter := ParseRetryAfter(resp.Header.Get("Retry-After"))
		return nil, &HTTPError{
			Status:     resp.StatusCode,
			Body:       fmt.Sprintf("%s: %s", p.name, string(respBody)),
			RetryAfter: retryAfter,
		}
	}
	return resp, nil
}

func (p *DeepSeekProvider) middlewareConfig(model string, req ChatRequest) MiddlewareConfig {
	return MiddlewareConfig{
		Provider: p.name,
		Model:    model,
		Caps:     p.Capabilities(),
		AuthType: "api_key",
		APIBase:  p.apiBase,
		Options:  req.Options,
	}
}
