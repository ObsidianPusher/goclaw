package providers

import (
	"encoding/json"
	"log/slog"
	"strings"
)

// CacheBoundaryMarker separates stable from dynamic prompt content.
// Exported so agent package can assert consistency (agent has its own copy
// to avoid circular import; agent_test verifies they match).
const CacheBoundaryMarker = "<!-- GOCLAW_CACHE_BOUNDARY -->"

// splitSystemPromptForCache splits a system prompt at the cache boundary marker.
// Returns 2 blocks if boundary found: stable (with cache_control) + dynamic (without).
// Returns 1 block with cache_control if no boundary (backwards compat).
func splitSystemPromptForCache(content string) []map[string]any {
	ephemeral := map[string]any{"type": "ephemeral"}
	before, after, ok := strings.Cut(content, CacheBoundaryMarker)
	if !ok {
		return []map[string]any{
			{"type": "text", "text": content, "cache_control": ephemeral},
		}
	}
	stable := strings.TrimSpace(before)
	dynamic := strings.TrimSpace(after)
	blocks := []map[string]any{
		{"type": "text", "text": stable, "cache_control": ephemeral},
	}
	if dynamic != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": dynamic})
	}
	return blocks
}

// buildRawBlock reconstructs a complete content block from streaming data.
// This is needed to preserve thinking blocks (with signatures) for tool use passback.
func (p *AnthropicProvider) buildRawBlock(blockType string, result *ChatResponse, toolCallJSON map[int]string, _ int) json.RawMessage {
	switch blockType {
	case "thinking":
		block := map[string]any{
			"type":     "thinking",
			"thinking": result.Thinking,
		}
		if result.ThinkingSignature != "" {
			block["signature"] = result.ThinkingSignature
		}
		if b, err := json.Marshal(block); err == nil {
			return b
		}
	case "text":
		block := map[string]any{
			"type": "text",
			"text": result.Content,
		}
		if b, err := json.Marshal(block); err == nil {
			return b
		}
	case "tool_use":
		if len(result.ToolCalls) > 0 {
			tc := result.ToolCalls[len(result.ToolCalls)-1]
			// Parse accumulated JSON for this tool call
			args := make(map[string]any)
			for i, rawJSON := range toolCallJSON {
				if i == len(result.ToolCalls)-1 && rawJSON != "" {
					_ = json.Unmarshal([]byte(rawJSON), &args)
				}
			}
			block := map[string]any{
				"type":  "tool_use",
				"id":    tc.ID,
				"name":  tc.Name,
				"input": args,
			}
			if b, err := json.Marshal(block); err == nil {
				return b
			}
		}
	case "redacted_thinking":
		// Pass through as-is (we don't have the encrypted data in streaming)
		block := map[string]any{
			"type": "redacted_thinking",
		}
		if b, err := json.Marshal(block); err == nil {
			return b
		}
	}
	return nil
}

func (p *AnthropicProvider) buildRequestBody(model string, req ChatRequest, stream bool) map[string]any {
	// Separate system messages and build conversation messages
	var systemBlocks []map[string]any
	var messages []map[string]any
	inputMessages := normalizeAnthropicMessages(normalizeMessagesForRequest(req.Messages))

	for _, msg := range inputMessages {
		switch msg.Role {
		case "system":
			systemBlocks = append(systemBlocks, splitSystemPromptForCache(msg.Content)...)

		case "user":
			if toolBlocks, ok := parseAnthropicToolResultBundle(msg.Content); ok {
				messages = append(messages, map[string]any{
					"role":    "user",
					"content": toolBlocks,
				})
				continue
			}
			if len(msg.Images) > 0 {
				var blocks []map[string]any
				for _, img := range msg.Images {
					blocks = append(blocks, map[string]any{
						"type": "image",
						"source": map[string]any{
							"type":       "base64",
							"media_type": img.MimeType,
							"data":       img.Data,
						},
					})
				}
				if msg.Content != "" {
					blocks = append(blocks, map[string]any{
						"type": "text",
						"text": msg.Content,
					})
				}
				messages = append(messages, map[string]any{
					"role":    "user",
					"content": blocks,
				})
			} else {
				messages = append(messages, map[string]any{
					"role":    "user",
					"content": msg.Content,
				})
			}

		case "assistant":
			// If we have raw content blocks (from Anthropic thinking), use them directly
			// to preserve thinking blocks + signatures for tool use passback.
			if msg.RawAssistantContent != nil {
				var rawBlocks []json.RawMessage
				if json.Unmarshal(msg.RawAssistantContent, &rawBlocks) == nil && len(rawBlocks) > 0 {
					messages = append(messages, map[string]any{
						"role":    "assistant",
						"content": rawBlocks,
					})
					continue
				}
			}

			var blocks []map[string]any
			if msg.Content != "" {
				blocks = append(blocks, map[string]any{
					"type": "text",
					"text": msg.Content,
				})
			}
			for _, tc := range msg.ToolCalls {
				blocks = append(blocks, map[string]any{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  tc.Name,
					"input": tc.Arguments,
				})
			}
			messages = append(messages, map[string]any{
				"role":    "assistant",
				"content": blocks,
			})

		}
	}

	body := map[string]any{
		"model":      model,
		"max_tokens": 4096,
		"messages":   messages,
	}

	if stream {
		body["stream"] = true
	}

	if len(systemBlocks) > 0 {
		body["system"] = systemBlocks
	}

	// Translate tools to Anthropic format
	if len(req.Tools) > 0 {
		var tools []map[string]any
		for _, t := range req.Tools {
			cleanedParams := CleanSchemaForProvider("anthropic", t.Function.Parameters)
			tool := map[string]any{
				"name":         t.Function.Name,
				"description":  t.Function.Description,
				"input_schema": cleanedParams,
			}
			tools = append(tools, tool)
		}
		// Add cache_control breakpoint to the last tool (caches tool definitions prefix).
		if len(tools) > 0 {
			tools[len(tools)-1]["cache_control"] = map[string]any{"type": "ephemeral"}
		}
		body["tools"] = tools
	}

	// Merge options
	if v, ok := req.Options[OptMaxTokens]; ok {
		body["max_tokens"] = v
	}
	if v, ok := req.Options[OptTemperature]; ok {
		body["temperature"] = v
	}

	// Enable extended thinking if thinking_level is set
	if level, ok := req.Options[OptThinkingLevel].(string); ok && level != "" && level != "off" {
		budget := anthropicThinkingBudget(level)
		body["thinking"] = map[string]any{
			"type":          "enabled",
			"budget_tokens": budget,
		}
		// Anthropic requires no temperature when thinking is enabled
		delete(body, "temperature")
		// Ensure max_tokens accommodates thinking budget + response
		if maxTok, ok := body["max_tokens"].(int); !ok || maxTok < budget+4096 {
			body["max_tokens"] = budget + 8192
		}
	}

	return body
}

// normalizeAnthropicMessages enforces Anthropic's tool-use transcript rules:
//  1. tool_result must directly answer a preceding assistant tool_use
//  2. consecutive tool results from the same assistant turn must be grouped into
//     a single user message with multiple tool_result blocks
//  3. orphaned tool messages are dropped instead of causing HTTP 400
func normalizeAnthropicMessages(msgs []Message) []Message {
	if len(msgs) == 0 {
		return nil
	}

	out := make([]Message, 0, len(msgs))
	pendingToolUses := make(map[string]bool)

	appendAssistant := func(msg Message) {
		out = append(out, msg)
		clear(pendingToolUses)
		for _, tc := range msg.ToolCalls {
			if tc.ID != "" {
				pendingToolUses[tc.ID] = true
			}
		}
	}

	for i := 0; i < len(msgs); i++ {
		msg := msgs[i]

		switch msg.Role {
		case "assistant":
			appendAssistant(msg)

		case "tool":
			if len(pendingToolUses) == 0 {
				slog.Warn("anthropic: dropping orphan tool result without preceding tool_use",
					"tool_call_id", msg.ToolCallID)
				continue
			}

			var blocks []map[string]any
			for i < len(msgs) && msgs[i].Role == "tool" {
				toolMsg := msgs[i]
				if toolMsg.ToolCallID == "" || !pendingToolUses[toolMsg.ToolCallID] {
					slog.Warn("anthropic: dropping mismatched tool result",
						"tool_call_id", toolMsg.ToolCallID)
					i++
					continue
				}

				blocks = append(blocks, map[string]any{
					"type":        "tool_result",
					"tool_use_id": toolMsg.ToolCallID,
					"content":     toolMsg.Content,
					"is_error":    toolMsg.IsError,
				})
				delete(pendingToolUses, toolMsg.ToolCallID)
				i++
			}
			i--

			if len(blocks) == 0 {
				continue
			}

			contentJSON, err := json.Marshal(blocks)
			if err != nil {
				slog.Warn("anthropic: failed to encode tool result blocks", "err", err)
				continue
			}
			out = append(out, Message{
				Role:    "user",
				Content: string(contentJSON),
			})
			clear(pendingToolUses)

		default:
			clear(pendingToolUses)
			out = append(out, msg)
		}
	}

	return out
}

func parseAnthropicToolResultBundle(content string) ([]map[string]any, bool) {
	if strings.TrimSpace(content) == "" || !strings.HasPrefix(strings.TrimSpace(content), "[") {
		return nil, false
	}

	var blocks []map[string]any
	if err := json.Unmarshal([]byte(content), &blocks); err != nil || len(blocks) == 0 {
		return nil, false
	}
	for _, block := range blocks {
		if block["type"] != "tool_result" {
			return nil, false
		}
	}
	return blocks, true
}

// anthropicThinkingBudget maps a thinking level to a token budget.
func anthropicThinkingBudget(level string) int {
	switch level {
	case "low":
		return 4096
	case "medium":
		return 10000
	case "high":
		return 32000
	default:
		return 10000
	}
}
