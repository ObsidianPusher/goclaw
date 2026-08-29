package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

func (p *OpenAIProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	model := p.resolveModel(req.Model)
	body := p.buildRequestBody(model, req, false)
	body = ApplyMiddlewares(body, p.middlewares, p.middlewareConfig(model, req))

	chatFn := p.chatRequestFn(ctx, body)

	resp, err := RetryDo(ctx, p.retryConfig, chatFn)

	// Auto-clamp max_tokens and retry once if the model rejects the value
	if err != nil {
		if clamped := clampMaxTokensFromError(err, body); clamped {
			slog.Info("max_tokens clamped, retrying", "model", model, "limit", clampedLimit(body))
			resp, err = RetryDo(ctx, p.retryConfig, chatFn)
		}
	}

	// Drop user-visible reasoning for models flagged as leakers (e.g. Kimi,
	// DeepSeek-Reasoner). Usage.ThinkingTokens is preserved so billing stays
	// correct (Phase 1 depends on this).
	if resp != nil {
		// Thinking must remain available for assistant tool-call history. DeepSeek
		// (and several OpenAI-compatible reasoning endpoints) reject the next
		// request when the reasoning emitted alongside a tool call is omitted.
		// Suppress it only for a final text response where it is not needed for
		// protocol continuity.
		suppressThinkingForFinalResponse(resp, req.Options, model)
	}

	return resp, err
}

// chatRequestFn returns a closure that performs a single non-streaming chat request.
// Shared between initial attempt and post-clamp retry to avoid duplication.
func (p *OpenAIProvider) chatRequestFn(ctx context.Context, body map[string]any) func() (*ChatResponse, error) {
	return func() (*ChatResponse, error) {
		respBody, err := p.doRequest(ctx, body)
		if err != nil {
			return nil, err
		}
		defer respBody.Close()

		// Read entire response to ensure connection can be reused
		data, err := io.ReadAll(respBody)
		if err != nil {
			return nil, fmt.Errorf("%s: read response: %w", p.name, err)
		}

		var oaiResp openAIResponse
		if err := json.Unmarshal(data, &oaiResp); err != nil {
			return nil, fmt.Errorf("%s: decode response: %w", p.name, err)
		}

		return p.parseResponse(&oaiResp), nil
	}
}

func (p *OpenAIProvider) ChatStream(ctx context.Context, req ChatRequest, onChunk func(StreamChunk)) (*ChatResponse, error) {
	model := p.resolveModel(req.Model)
	// stripThinking suppresses user-visible reasoning while leaving
	// Usage.ThinkingTokens untouched (the usage chunk below still records it).
	stripThinking, _ := req.Options[OptStripThinking].(bool)
	body := p.buildRequestBody(model, req, true)
	body = ApplyMiddlewares(body, p.middlewares, p.middlewareConfig(model, req))
	streamFn := func() (*ChatResponse, error) {
		respBody, err := p.doRequest(ctx, body)
		if err != nil {
			return nil, err
		}
		cb := NewCtxBody(ctx, respBody)
		defer cb.Close()

		result := &ChatResponse{FinishReason: "stop"}
		accumulators := make(map[int]*toolCallAccumulator)
		sawEvent := false

		sse := NewSSEScanner(cb)
		for sse.Next() {
			sawEvent = true
			data := sse.Data()

			var chunk openAIStreamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}

			if chunk.Usage != nil {
				result.Usage = &Usage{
					PromptTokens:     chunk.Usage.PromptTokens,
					CompletionTokens: chunk.Usage.CompletionTokens,
					TotalTokens:      chunk.Usage.TotalTokens,
				}
				if chunk.Usage.PromptTokensDetails != nil {
					result.Usage.CacheReadTokens = chunk.Usage.PromptTokensDetails.CachedTokens
				}
				if chunk.Usage.CompletionTokensDetails != nil && chunk.Usage.CompletionTokensDetails.ReasoningTokens > 0 {
					result.Usage.ThinkingTokens = chunk.Usage.CompletionTokensDetails.ReasoningTokens
				}
			}

			if len(chunk.Choices) == 0 {
				continue
			}

			delta := chunk.Choices[0].Delta
			reasoning := delta.ReasoningContent
			if reasoning == "" {
				reasoning = delta.Reasoning
			}
			// Always accumulate reasoning internally: tool-call turns must echo it
			// back on the following request even when user-visible thinking is
			// disabled. Only the callback is gated by stripThinking.
			if reasoning != "" {
				result.Thinking += reasoning
				if onChunk != nil && !stripThinking {
					onChunk(StreamChunk{Thinking: reasoning})
				}
			}
			if delta.Content != "" {
				result.Content += delta.Content
				if onChunk != nil {
					onChunk(StreamChunk{Content: delta.Content})
				}
			}

			for _, img := range delta.Images {
				mimeType, b64Data, err := parseDataURL(img.ImageURL.URL)
				if err != nil {
					slog.Warn("openai_stream: skipping malformed image data URL",
						"type", img.Type, "url_len", len(img.ImageURL.URL), "error", err)
					continue
				}
				result.Images = append(result.Images, ImageContent{
					MimeType: mimeType,
					Data:     b64Data,
				})
			}

			for _, tc := range delta.ToolCalls {
				acc, ok := accumulators[tc.Index]
				if !ok {
					acc = &toolCallAccumulator{
						ToolCall: ToolCall{ID: tc.ID, Name: strings.TrimSpace(tc.Function.Name)},
					}
					accumulators[tc.Index] = acc
				}
				if tc.Function.Name != "" {
					acc.Name = strings.TrimSpace(tc.Function.Name)
				}
				acc.rawArgs += tc.Function.Arguments
				if tc.Function.ThoughtSignature != "" {
					acc.thoughtSig = tc.Function.ThoughtSignature
				}
			}

			if chunk.Choices[0].FinishReason != "" {
				result.FinishReason = chunk.Choices[0].FinishReason
			}
		}

		if err := sse.Err(); err != nil {
			if !sawEvent {
				return nil, MarkRetryable(fmt.Errorf("%s: stream read error before first event: %w", p.name, err))
			}
			return nil, fmt.Errorf("%s: stream read error: %w", p.name, err)
		}
		if !sawEvent {
			return nil, MarkRetryable(fmt.Errorf("%s: stream returned no SSE events; check api_base and upstream API compatibility", p.name))
		}

		for i := 0; i < len(accumulators); i++ {
			acc := accumulators[i]
			args := make(map[string]any)
			if err := json.Unmarshal([]byte(acc.rawArgs), &args); err != nil && acc.rawArgs != "" {
				slog.Warn("openai_stream: failed to parse tool call arguments",
					"tool", acc.Name, "raw_len", len(acc.rawArgs), "error", err)
				acc.ParseError = fmt.Sprintf("malformed JSON (%d chars): %v", len(acc.rawArgs), err)
			}
			acc.Arguments = args
			if acc.thoughtSig != "" {
				acc.Metadata = map[string]string{"thought_signature": acc.thoughtSig}
			}
			result.ToolCalls = append(result.ToolCalls, acc.ToolCall)
		}

		if len(result.ToolCalls) > 0 && result.FinishReason != "length" {
			result.FinishReason = "tool_calls"
		}
		// Models that require reasoning_content replay (DeepSeek, Kimi) must preserve
		// thinking in history even for final responses. Clearing it causes HTTP 400
		// on subsequent requests because these APIs validate that reasoning_content
		// is echoed back for ALL assistant messages when thinking mode is active.
		if stripThinking && len(result.ToolCalls) == 0 && !openAIWireAssistantReasoningContent(model) {
			result.Thinking = ""
		}

		if onChunk != nil {
			onChunk(StreamChunk{Done: true})
		}
		return result, nil
	}

	resp, err := RetryDo(ctx, p.retryConfig, streamFn)
	if err != nil && clampMaxTokensFromError(err, body) {
		slog.Info("max_tokens clamped, retrying stream", "model", model, "limit", clampedLimit(body))
		resp, err = RetryDo(ctx, p.retryConfig, streamFn)
	}
	return resp, err
}

func suppressThinkingForFinalResponse(resp *ChatResponse, options map[string]any, model string) {
	if resp == nil || len(resp.ToolCalls) > 0 {
		return
	}
	// Models that require reasoning_content replay (DeepSeek, Kimi) must preserve
	// thinking in history even for final responses. Clearing it causes HTTP 400
	// on subsequent requests because these APIs validate that reasoning_content
	// is echoed back for ALL assistant messages when thinking mode is active.
	if openAIWireAssistantReasoningContent(model) {
		return
	}
	if strip, _ := options[OptStripThinking].(bool); strip {
		resp.Thinking = ""
	}
}

const maxToolCallIDLen = 40

// normalizeMistralToolCallID deterministically maps any tool call ID to a
// 9-character alphanumeric string required by the Mistral API.
// Uses SHA-256 of the full ID to avoid prefix-dependent collisions.
func normalizeMistralToolCallID(id string) string {
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:])[:9]
}

// wireToolCallID dispatches to Mistral-specific normalization (9-char alnum)
// or the standard OpenAI truncation (40-char max) based on the provider.
func (p *OpenAIProvider) wireToolCallID(id string) string {
	if p.name == "mistral" || p.providerType == "mistral" {
		return normalizeMistralToolCallID(id)
	}
	return truncateToolCallID(id)
}

// truncateToolCallID deterministically fits tool call IDs into OpenAI's 40-char
// limit. Prefix truncation can alias distinct legacy IDs that only diverge after
// byte 40, so we hash the full original ID when shortening is needed.
//
// Fresh tool calls from the agent loop already go through uniquifyToolCallIDs
// (which produces 40-char hashed IDs), so this is a no-op for those. This
// function catches replayed/legacy history entries that bypassed uniquification.
func truncateToolCallID(id string) string {
	if len(id) <= maxToolCallIDLen {
		return id
	}
	hash := sha256.Sum256([]byte(id))
	return "call_" + hex.EncodeToString(hash[:])[:maxToolCallIDLen-len("call_")]
}
