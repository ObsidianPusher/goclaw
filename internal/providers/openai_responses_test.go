package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIResponsesProviderResponsesEndpoint(t *testing.T) {
	tests := []struct {
		base string
		want string
	}{
		{"https://api.openai.com", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1", "https://api.openai.com/v1/responses"},
		{"https://api.api2cn.com", "https://api.api2cn.com/v1/responses"},
		{"https://proxy.example.com/openai/v1", "https://proxy.example.com/openai/v1/responses"},
		{"https://proxy.example.com/responses", "https://proxy.example.com/responses"},
	}

	for _, tc := range tests {
		t.Run(tc.base, func(t *testing.T) {
			p := NewOpenAIResponsesProvider("test", "key", tc.base, "")
			if got := p.responsesEndpoint(); got != tc.want {
				t.Fatalf("responsesEndpoint() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOpenAIResponsesProviderChatStreamErrorsOnEmptyNonSSEBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/v1/responses" {
			t.Fatalf("path = %q, want /v1/responses", got)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<html>not sse</html>")
	}))
	defer srv.Close()

	p := NewOpenAIResponsesProvider("api2cn", "key", srv.URL, "gpt-5.4")
	_, err := p.ChatStream(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
		Model:    "gpt-5.4",
	}, nil)
	if err == nil {
		t.Fatal("ChatStream() error = nil, want non-SSE error")
	}
	if !strings.Contains(err.Error(), "no SSE events") {
		t.Fatalf("ChatStream() error = %q, want mention of no SSE events", err.Error())
	}
}

func TestOpenAIResponsesProviderBuildRequestBodyNormalizesReasoningAndAssistantContent(t *testing.T) {
	p := NewOpenAIResponsesProvider("api2cn", "key", "https://api.api2cn.com", "gpt-5.4")

	body := p.buildRequestBody(ChatRequest{
		Model: "gpt-5.4",
		Messages: []Message{
			{Role: "system", Content: "system prompt"},
			{Role: "assistant", Content: "previous answer"},
			{Role: "user", Content: "next question"},
		},
		Options: map[string]any{OptThinkingLevel: "xhigh"},
	}, true)

	reasoning, ok := body["reasoning"].(map[string]any)
	if !ok {
		t.Fatalf("reasoning = %T, want map", body["reasoning"])
	}
	if got := reasoning["effort"]; got != "high" {
		t.Fatalf("reasoning.effort = %v, want high", got)
	}

	input, ok := body["input"].([]any)
	if !ok || len(input) != 2 {
		t.Fatalf("input = %#v, want 2 message items", body["input"])
	}

	assistant, ok := input[0].(map[string]any)
	if !ok {
		t.Fatalf("assistant input[0] = %T, want map", input[0])
	}
	var part map[string]any
	switch content := assistant["content"].(type) {
	case []any:
		if len(content) != 1 {
			t.Fatalf("assistant content = %#v, want 1 output_text part", assistant["content"])
		}
		var ok bool
		part, ok = content[0].(map[string]any)
		if !ok {
			t.Fatalf("assistant content[0] = %T, want map", content[0])
		}
	case []map[string]any:
		if len(content) != 1 {
			t.Fatalf("assistant content = %#v, want 1 output_text part", assistant["content"])
		}
		part = content[0]
	default:
		t.Fatalf("assistant content = %T, want slice", assistant["content"])
	}
	if got := part["type"]; got != "output_text" {
		t.Fatalf("assistant content type = %v, want output_text", got)
	}
}

func TestOpenAIResponsesProviderBuildRequestBodyIgnoresAssistantImages(t *testing.T) {
	p := NewOpenAIResponsesProvider("api2cn", "key", "https://api.api2cn.com", "gpt-5.4")

	body := p.buildRequestBody(ChatRequest{
		Model: "gpt-5.4",
		Messages: []Message{
			{
				Role: "assistant",
				Content: "previous answer",
				Images: []ImageContent{{MimeType: "image/png", Data: "abc=="}},
			},
			{Role: "user", Content: "next question"},
		},
	}, false)

	input, ok := body["input"].([]any)
	if !ok {
		t.Fatalf("input = %T, want []any", body["input"])
	}
	if len(input) == 0 {
		t.Fatal("input is empty")
	}
	msg, ok := input[0].(map[string]any)
	if !ok {
		t.Fatalf("input[0] = %T, want map", input[0])
	}
	content, ok := msg["content"].([]map[string]any)
	if !ok {
		t.Fatalf("assistant content = %T, want []map[string]any", msg["content"])
	}
	for _, part := range content {
		if part["type"] == "input_image" {
			t.Fatalf("assistant message must not include input_image parts: %#v", content)
		}
	}
}

func TestOpenAIResponsesProviderChatUsesJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/v1/responses" {
			t.Fatalf("path = %q, want /v1/responses", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body["stream"] != false {
			t.Fatalf("stream = %v, want false", body["stream"])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "resp_1",
			"object": "response",
			"model":  "gpt-5.4",
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"role": "assistant",
					"content": []map[string]any{
						{"type": "output_text", "text": "pong"},
					},
				},
			},
			"usage": map[string]any{
				"input_tokens":  3,
				"output_tokens": 1,
				"total_tokens":  4,
			},
		})
	}))
	defer srv.Close()

	p := NewOpenAIResponsesProvider("api2cn", "key", srv.URL, "gpt-5.4")
	resp, err := p.Chat(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
		Model:    "gpt-5.4",
	})
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if resp.Content != "pong" {
		t.Fatalf("Content = %q, want pong", resp.Content)
	}
}

func TestOpenAIResponsesProviderChatStreamFallsBackToJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body["stream"] != true {
			t.Fatalf("stream = %v, want true", body["stream"])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "resp_1",
			"object": "response",
			"model":  "gpt-5.4",
			"status": "completed",
			"output": []map[string]any{
				{
					"type": "message",
					"role": "assistant",
					"content": []map[string]any{
						{"type": "output_text", "text": "pong"},
					},
				},
			},
		})
	}))
	defer srv.Close()

	p := NewOpenAIResponsesProvider("api2cn", "key", srv.URL, "gpt-5.4")
	var chunks []StreamChunk
	resp, err := p.ChatStream(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
		Model:    "gpt-5.4",
	}, func(chunk StreamChunk) {
		chunks = append(chunks, chunk)
	})
	if err != nil {
		t.Fatalf("ChatStream() error = %v", err)
	}
	if resp.Content != "pong" {
		t.Fatalf("Content = %q, want pong", resp.Content)
	}
	if len(chunks) < 2 || chunks[0].Content != "pong" || !chunks[len(chunks)-1].Done {
		t.Fatalf("chunks = %#v, want content then done", chunks)
	}
}
