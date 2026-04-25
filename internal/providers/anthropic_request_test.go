package providers

import (
	"encoding/json"
	"testing"
)

func TestNormalizeAnthropicMessages_GroupsConsecutiveToolResults(t *testing.T) {
	msgs := []Message{
		{Role: "user", Content: "start"},
		{Role: "assistant", ToolCalls: []ToolCall{
			{ID: "call_1", Name: "search", Arguments: map[string]any{"q": "a"}},
			{ID: "call_2", Name: "fetch", Arguments: map[string]any{"url": "b"}},
		}},
		{Role: "tool", ToolCallID: "call_1", Content: "result-1"},
		{Role: "tool", ToolCallID: "call_2", Content: "result-2"},
	}

	got := normalizeAnthropicMessages(msgs)
	if len(got) != 3 {
		t.Fatalf("len(normalizeAnthropicMessages) = %d, want 3", len(got))
	}
	if got[2].Role != "user" {
		t.Fatalf("grouped tool results role = %q, want user", got[2].Role)
	}

	var blocks []map[string]any
	if err := json.Unmarshal([]byte(got[2].Content), &blocks); err != nil {
		t.Fatalf("unmarshal grouped content: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("len(grouped blocks) = %d, want 2", len(blocks))
	}
	if blocks[0]["tool_use_id"] != "call_1" || blocks[1]["tool_use_id"] != "call_2" {
		t.Fatalf("unexpected grouped tool ids: %#v", blocks)
	}
}

func TestNormalizeAnthropicMessages_DropsOrphanToolResults(t *testing.T) {
	msgs := []Message{
		{Role: "user", Content: "hello"},
		{Role: "tool", ToolCallID: "orphan", Content: "stale"},
		{Role: "assistant", Content: "world"},
	}

	got := normalizeAnthropicMessages(msgs)
	if len(got) != 2 {
		t.Fatalf("len(normalizeAnthropicMessages) = %d, want 2", len(got))
	}
	for _, msg := range got {
		if msg.Role == "tool" {
			t.Fatalf("orphan tool result should be dropped: %#v", got)
		}
	}
}

func TestAnthropicBuildRequestBody_EncodesGroupedToolResultsAsSingleUserMessage(t *testing.T) {
	p := NewAnthropicProvider("test-key")
	body := p.buildRequestBody("claude-sonnet-4-6", ChatRequest{
		Messages: []Message{
			{Role: "user", Content: "hello"},
			{Role: "assistant", ToolCalls: []ToolCall{
				{ID: "call_1", Name: "search", Arguments: map[string]any{"q": "a"}},
				{ID: "call_2", Name: "fetch", Arguments: map[string]any{"url": "b"}},
			}},
			{Role: "tool", ToolCallID: "call_1", Content: "result-1"},
			{Role: "tool", ToolCallID: "call_2", Content: "result-2"},
		},
	}, false)

	wireMsgs, ok := body["messages"].([]map[string]any)
	if !ok {
		t.Fatalf("messages type = %T, want []map[string]any", body["messages"])
	}
	if len(wireMsgs) != 3 {
		t.Fatalf("len(body.messages) = %d, want 3", len(wireMsgs))
	}
	if wireMsgs[2]["role"] != "user" {
		t.Fatalf("wire role = %v, want user", wireMsgs[2]["role"])
	}
	content, ok := wireMsgs[2]["content"].([]map[string]any)
	if !ok {
		t.Fatalf("wire content type = %T, want []map[string]any", wireMsgs[2]["content"])
	}
	if len(content) != 2 {
		t.Fatalf("len(wire content) = %d, want 2", len(content))
	}
}
