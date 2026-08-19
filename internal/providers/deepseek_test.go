package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
