package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// OpenAIResponsesProvider implements the API-key authenticated OpenAI
// Responses API. This is distinct from CodexProvider, which targets the
// chatgpt.com OAuth backend at /codex/responses.
type OpenAIResponsesProvider struct {
	name         string
	apiKey       string
	apiBase      string
	defaultModel string
	client       *http.Client
	retryConfig  RetryConfig
}

func NewOpenAIResponsesProvider(name, apiKey, apiBase, defaultModel string) *OpenAIResponsesProvider {
	if apiBase == "" {
		apiBase = "https://api.openai.com/v1"
	}
	apiBase = strings.TrimRight(apiBase, "/")
	if defaultModel == "" {
		defaultModel = "gpt-5.4"
	}
	return &OpenAIResponsesProvider{
		name:         name,
		apiKey:       apiKey,
		apiBase:      apiBase,
		defaultModel: defaultModel,
		client:       NewDefaultHTTPClient(),
		retryConfig:  DefaultRetryConfig(),
	}
}

func (p *OpenAIResponsesProvider) Name() string           { return p.name }
func (p *OpenAIResponsesProvider) DefaultModel() string   { return p.defaultModel }
func (p *OpenAIResponsesProvider) SupportsThinking() bool { return true }

func (p *OpenAIResponsesProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		Streaming:        true,
		ToolCalling:      true,
		StreamWithTools:  true,
		Thinking:         true,
		Vision:           true,
		CacheControl:     false,
		ImageGeneration:  true,
		MaxContextWindow: 1_000_000,
		TokenizerID:      "o200k_base",
	}
}

func (p *OpenAIResponsesProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	body := p.buildRequestBody(req, false)
	resp, err := RetryDo(ctx, p.retryConfig, func() (*http.Response, error) {
		return p.doRequest(ctx, body)
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, err := parseOpenAIResponsesJSON(resp.Body)
	if err != nil {
		return nil, err
	}
	if stripThinking, _ := req.Options[OptStripThinking].(bool); stripThinking {
		result.Thinking = ""
	}
	return result, nil
}

func (p *OpenAIResponsesProvider) ChatStream(ctx context.Context, req ChatRequest, onChunk func(StreamChunk)) (*ChatResponse, error) {
	tmp := &CodexProvider{name: p.name, apiBase: p.apiBase, defaultModel: p.defaultModel}
	body := p.buildRequestBody(req, true)

	stripThinking, _ := req.Options[OptStripThinking].(bool)
	streamFn := func() (*ChatResponse, error) {
		resp, err := p.doRequest(ctx, body)
		if err != nil {
			return nil, err
		}

		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		if !strings.Contains(contentType, "text/event-stream") {
			defer resp.Body.Close()
			result, err := parseOpenAIResponsesJSON(resp.Body)
			if err != nil {
				return nil, MarkRetryable(fmt.Errorf("%s: responses stream returned no SSE events and the body was not valid JSON; check api_base", p.name))
			}
			if stripThinking {
				result.Thinking = ""
			}
			emitOpenAIResponsesChunks(result, onChunk, stripThinking)
			return result, nil
		}

		cb := NewCtxBody(ctx, resp.Body)
		defer cb.Close()
		var raw bytes.Buffer
		reader := io.TeeReader(cb, &raw)

		result := &ChatResponse{FinishReason: "stop"}
		toolCalls := make(map[string]*codexToolCallAcc)
		streamState := newCodexMessageStreamState()
		imageState := newCodexImageState()
		sawEvent := false

		sse := NewSSEScanner(reader)
		for sse.Next() {
			sawEvent = true
			data := sse.Data()

			var event codexSSEEvent
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				continue
			}
			if err := tmp.processSSEEvent(&event, result, toolCalls, streamState, imageState, onChunk, stripThinking); err != nil {
				return nil, err
			}
		}
		if err := sse.Err(); err != nil {
			if !sawEvent {
				return nil, MarkRetryable(fmt.Errorf("%s: stream read error before first event: %w", p.name, err))
			}
			return nil, fmt.Errorf("%s: stream read error: %w", p.name, err)
		}
		if !sawEvent {
			if raw.Len() > 0 {
				fallback, err := parseOpenAIResponsesJSON(bytes.NewReader(raw.Bytes()))
				if err == nil {
					if stripThinking {
						fallback.Thinking = ""
					}
					emitOpenAIResponsesChunks(fallback, onChunk, stripThinking)
					return fallback, nil
				}
			}
			return nil, MarkRetryable(fmt.Errorf("%s: responses stream returned no SSE events; check api_base", p.name))
		}

		imageState.appendToResponse(result)
		for _, acc := range toolCalls {
			if acc.name == "" {
				continue
			}
			args := make(map[string]any)
			var parseErr string
			if err := json.Unmarshal([]byte(acc.rawArgs), &args); err != nil && acc.rawArgs != "" {
				parseErr = fmt.Sprintf("malformed JSON (%d chars): %v", len(acc.rawArgs), err)
			}
			result.ToolCalls = append(result.ToolCalls, ToolCall{
				ID:         acc.callID,
				Name:       acc.name,
				Arguments:  args,
				ParseError: parseErr,
			})
		}
		if len(result.ToolCalls) > 0 && result.FinishReason != "length" {
			result.FinishReason = "tool_calls"
		}
		if onChunk != nil {
			onChunk(StreamChunk{Done: true})
		}
		return result, nil
	}

	return RetryDo(ctx, p.retryConfig, streamFn)
}

func (p *OpenAIResponsesProvider) buildRequestBody(req ChatRequest, stream bool) map[string]any {
	model := req.Model
	if model == "" {
		model = p.defaultModel
	}

	var instructionsParts []string
	input := make([]any, 0, len(req.Messages))

	for _, m := range normalizeMessagesForRequest(req.Messages) {
		switch m.Role {
		case "system":
			if text := strings.TrimSpace(m.Content); text != "" {
				instructionsParts = append(instructionsParts, text)
			}

		case "user", "assistant":
			if len(m.ToolCalls) > 0 {
				for _, tc := range m.ToolCalls {
					argsJSON, _ := json.Marshal(tc.Arguments)
					callID := toFcID(tc.ID)
					input = append(input, map[string]any{
						"type":      "function_call",
						"id":        callID,
						"call_id":   callID,
						"name":      tc.Name,
						"arguments": string(argsJSON),
					})
				}
			}
			if message := buildOpenAIResponsesMessageInput(m); message != nil {
				input = append(input, message)
			}

		case "tool":
			input = append(input, map[string]any{
				"type":    "function_call_output",
				"call_id": toFcID(m.ToolCallID),
				"output":  m.Content,
			})
		}
	}

	body := map[string]any{
		"model":  model,
		"input":  input,
		"stream": stream,
		"store":  false,
	}
	if len(instructionsParts) > 0 {
		body["instructions"] = strings.Join(instructionsParts, "\n\n")
	}

	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			if t.Type == "image_generation" {
				tools = append(tools, map[string]any{
					"type":           "image_generation",
					"action":         "generate",
					"model":          "gpt-image-2",
					"output_format":  "png",
					"partial_images": 1,
				})
				continue
			}
			tools = append(tools, map[string]any{
				"type":        "function",
				"name":        t.Function.Name,
				"description": t.Function.Description,
				"parameters":  NormalizeSchema("openai_compat", t.Function.Parameters),
			})
		}
		body["tools"] = tools
	}

	if level, ok := req.Options[OptThinkingLevel].(string); ok {
		if effort := normalizeOpenAIResponsesReasoningEffort(level); effort != "" {
			body["reasoning"] = map[string]any{"effort": effort}
		}
	}

	return body
}

func buildOpenAIResponsesMessageInput(m Message) map[string]any {
	parts := make([]map[string]any, 0, len(m.Images)+1)
	if m.Content != "" {
		partType := "input_text"
		if m.Role == "assistant" {
			partType = "output_text"
		}
		parts = append(parts, map[string]any{
			"type": partType,
			"text": m.Content,
		})
	}
	if m.Role == "user" {
		for _, img := range m.Images {
		parts = append(parts, map[string]any{
			"type":      "input_image",
			"image_url": fmt.Sprintf("data:%s;base64,%s", img.MimeType, img.Data),
		})
		}
	}
	if len(parts) == 0 {
		return nil
	}

	item := map[string]any{
		"role":    m.Role,
		"content": parts,
	}
	if m.Phase != "" {
		item["phase"] = m.Phase
	}
	return item
}

func normalizeOpenAIResponsesReasoningEffort(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", "off", "none":
		return ""
	case "minimal", "low", "medium", "high":
		return strings.ToLower(strings.TrimSpace(level))
	case "xhigh":
		return "high"
	default:
		return ""
	}
}

func (p *OpenAIResponsesProvider) doRequest(ctx context.Context, body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("%s: marshal request: %w", p.name, err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.responsesEndpoint(), bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: create request: %w", p.name, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("OpenAI-Beta", "responses=v1")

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

func (p *OpenAIResponsesProvider) responsesEndpoint() string {
	base := strings.TrimRight(p.apiBase, "/")
	lower := strings.ToLower(base)
	switch {
	case strings.HasSuffix(lower, "/v1/responses"), strings.HasSuffix(lower, "/responses"):
		return base
	case strings.HasSuffix(lower, "/v1"):
		return base + "/responses"
	default:
		return base + "/v1/responses"
	}
}

func parseOpenAIResponsesJSON(r io.Reader) (*ChatResponse, error) {
	var resp codexAPIResponse
	if err := json.NewDecoder(r).Decode(&resp); err != nil {
		return nil, fmt.Errorf("responses: decode JSON response: %w", err)
	}
	return parseCodexAPIResponse(&resp), nil
}

func emitOpenAIResponsesChunks(result *ChatResponse, onChunk func(StreamChunk), stripThinking bool) {
	if onChunk == nil || result == nil {
		return
	}
	if !stripThinking && result.Thinking != "" {
		onChunk(StreamChunk{Thinking: result.Thinking})
	}
	if result.Content != "" {
		onChunk(StreamChunk{Content: result.Content})
	}
	if len(result.Images) > 0 {
		onChunk(StreamChunk{Images: result.Images})
	}
	onChunk(StreamChunk{Done: true})
}
