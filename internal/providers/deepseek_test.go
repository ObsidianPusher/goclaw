package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeepSeekStream_ReasoningAliasIsReplayedForToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning\":\"tool reasoning\",\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()

	p := NewDeepSeekProvider("deepseek", "test-key", server.URL, "deepseek-v4-flash")
	p.retryConfig.Attempts = 1
	resp, err := p.ChatStream(context.Background(), ChatRequest{
		Model:    "deepseek-v4-flash",
		Messages: []Message{{Role: "user", Content: "find it"}},
	}, func(StreamChunk) {})
	if err != nil {
		t.Fatalf("ChatStream() error: %v", err)
	}
	if resp.Thinking != "tool reasoning" {
		t.Fatalf("Thinking = %q, want reasoning alias preserved for replay", resp.Thinking)
	}

	body := p.buildRequestBody("deepseek-v4-flash", ChatRequest{Messages: []Message{
		{Role: "user", Content: "find it"},
		{Role: "assistant", Thinking: resp.Thinking, ToolCalls: resp.ToolCalls},
		{Role: "tool", ToolCallID: "call_1", Content: "result"},
	}}, true)
	messages := body["messages"].([]map[string]any)
	encoded, err := json.Marshal(messages[1])
	if err != nil {
		t.Fatalf("marshal assistant message: %v", err)
	}
	var assistant map[string]any
	if err := json.Unmarshal(encoded, &assistant); err != nil {
		t.Fatalf("unmarshal assistant message: %v", err)
	}
	if got := assistant["reasoning_content"]; got != "tool reasoning" {
		t.Fatalf("reasoning_content = %v, want replayed reasoning", got)
	}
}

func TestDeepSeekRequest_CollapsesToolCycleWithoutReasoningContent(t *testing.T) {
	p := NewDeepSeekProvider("deepseek", "test-key", "https://api.deepseek.com/v1", "deepseek-chat")
	body := p.buildRequestBody("deepseek-chat", ChatRequest{Messages: []Message{
		{Role: "user", Content: "inspect the workspace"},
		{
			Role:      "assistant",
			ToolCalls: []ToolCall{{ID: "call_missing_reasoning", Name: "exec", Arguments: map[string]any{"command": "pwd"}}},
		},
		{Role: "tool", ToolCallID: "call_missing_reasoning", Content: "/workspace"},
		{Role: "user", Content: "continue"},
	}}, true)

	messages := body["messages"].([]map[string]any)
	for _, message := range messages {
		if _, hasToolCalls := message["tool_calls"]; hasToolCalls {
			t.Fatalf("DeepSeek request must not replay a tool cycle without reasoning_content: %#v", message)
		}
		if message["role"] == "tool" {
			t.Fatalf("DeepSeek request must not replay an orphaned tool result: %#v", message)
		}
	}
	if len(messages) != 1 {
		t.Fatalf("messages len = %d, want 1 after collapse: %#v", len(messages), messages)
	}
	if messages[0]["role"] != "user" || !strings.Contains(messages[0]["content"].(string), "/workspace") {
		t.Fatalf("collapsed tool result must merge into preceding user context: %#v", messages[0])
	}
	for i := 1; i < len(messages); i++ {
		if messages[i-1]["role"] == messages[i]["role"] {
			t.Fatalf("adjacent roles must be normalized: %#v", messages)
		}
	}
}

// TestDeepSeek_ThinkingPreservedForHistoryReplay verifies that thinking content
// is preserved in ChatResponse.Thinking even when OptStripThinking is true and
// there are no tool calls. DeepSeek requires reasoning_content to be echoed back
// in conversation history; clearing it causes HTTP 400 on subsequent requests.
func TestDeepSeek_ThinkingPreservedForHistoryReplay(t *testing.T) {
	// Non-streaming path: thinking must be preserved even with OptStripThinking
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"final answer","reasoning_content":"internal reasoning"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	p := NewDeepSeekProvider("deepseek", "test-key", server.URL, "deepseek-chat")
	p.retryConfig.Attempts = 1

	resp, err := p.Chat(context.Background(), ChatRequest{
		Model:    "deepseek-chat",
		Messages: []Message{{Role: "user", Content: "think"}},
		Options:  map[string]any{OptStripThinking: true},
	})
	if err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
	if resp.Thinking != "internal reasoning" {
		t.Fatalf("Chat() Thinking = %q, want preserved for history replay", resp.Thinking)
	}

	// Verify the thinking is included in the next request's history
	body := p.buildRequestBody("deepseek-chat", ChatRequest{Messages: []Message{
		{Role: "user", Content: "think"},
		{Role: "assistant", Content: "final answer", Thinking: resp.Thinking},
		{Role: "user", Content: "follow up"},
	}}, false)
	messages := body["messages"].([]map[string]any)
	assistantMsg := messages[1]
	if rc, ok := assistantMsg["reasoning_content"]; !ok || rc != "internal reasoning" {
		t.Fatalf("buildRequestBody: assistant message reasoning_content = %v, want preserved", rc)
	}
}

// TestDeepSeekStream_ThinkingPreservedForHistoryReplay verifies streaming path
// preserves thinking for history replay even with OptStripThinking.
func TestDeepSeekStream_ThinkingPreservedForHistoryReplay(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"reasoning_content":"internal reasoning"},"finish_reason":""}]}

data: {"choices":[{"delta":{"content":"final answer"},"finish_reason":"stop"}]}

data: [DONE]

`))
	}))
	defer server.Close()

	p := NewDeepSeekProvider("deepseek", "test-key", server.URL, "deepseek-chat")
	p.retryConfig.Attempts = 1

	var streamedThinking strings.Builder
	resp, err := p.ChatStream(context.Background(), ChatRequest{
		Model:    "deepseek-chat",
		Messages: []Message{{Role: "user", Content: "think"}},
		Options:  map[string]any{OptStripThinking: true},
	}, func(chunk StreamChunk) {
		if chunk.Thinking != "" {
			streamedThinking.WriteString(chunk.Thinking)
		}
	})
	if err != nil {
		t.Fatalf("ChatStream() error: %v", err)
	}

	// Thinking should be preserved in result for history replay
	if resp.Thinking != "internal reasoning" {
		t.Fatalf("ChatStream() Thinking = %q, want preserved for history replay", resp.Thinking)
	}

	// Verify the thinking is included in the next request's history
	body := p.buildRequestBody("deepseek-chat", ChatRequest{Messages: []Message{
		{Role: "user", Content: "think"},
		{Role: "assistant", Content: "final answer", Thinking: resp.Thinking},
		{Role: "user", Content: "follow up"},
	}}, true)
	messages := body["messages"].([]map[string]any)
	assistantMsg := messages[1]
	if rc, ok := assistantMsg["reasoning_content"]; !ok || rc != "internal reasoning" {
		t.Fatalf("buildRequestBody: assistant message reasoning_content = %v, want preserved", rc)
	}
}
