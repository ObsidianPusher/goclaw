package providers

import "testing"

func TestNormalizeMessagesForRequest_DropsOrphanToolResults(t *testing.T) {
	msgs := []Message{
		{Role: "user", Content: "hello"},
		{Role: "tool", ToolCallID: "orphan", Content: "stale"},
		{Role: "assistant", Content: "world"},
	}

	got := normalizeMessagesForRequest(msgs)
	if len(got) != 2 {
		t.Fatalf("len(normalizeMessagesForRequest) = %d, want 2", len(got))
	}
	for _, msg := range got {
		if msg.Role == "tool" {
			t.Fatalf("unexpected tool message after normalization: %#v", got)
		}
	}
}

func TestNormalizeMessagesForRequest_SynthesizesMissingToolResults(t *testing.T) {
	msgs := []Message{
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "search"}}},
		{Role: "user", Content: "next"},
	}

	got := normalizeMessagesForRequest(msgs)
	if len(got) != 3 {
		t.Fatalf("len(normalizeMessagesForRequest) = %d, want 3", len(got))
	}
	if got[1].Role != "tool" || got[1].ToolCallID != "call_1" {
		t.Fatalf("missing synthesized tool result: %#v", got)
	}
	if got[1].Content != normalizedMissingToolResult || !got[1].IsError {
		t.Fatalf("unexpected synthesized tool payload: %#v", got[1])
	}
}

func TestNormalizeMessagesForRequest_DeduplicatesAssistantToolCallIDs(t *testing.T) {
	msgs := []Message{
		{
			Role: "assistant",
			ToolCalls: []ToolCall{
				{ID: "dup", Name: "search"},
				{ID: "dup", Name: "fetch"},
			},
			RawAssistantContent: []byte(`[{"type":"tool_use","id":"dup"}]`),
		},
		{Role: "tool", ToolCallID: "dup", Content: "r1"},
		{Role: "tool", ToolCallID: "dup", Content: "r2"},
	}

	got := normalizeMessagesForRequest(msgs)
	if len(got) != 3 {
		t.Fatalf("len(normalizeMessagesForRequest) = %d, want 3", len(got))
	}
	if got[0].ToolCalls[0].ID == got[0].ToolCalls[1].ID {
		t.Fatalf("tool call ids were not deduplicated: %#v", got[0].ToolCalls)
	}
	if got[0].RawAssistantContent != nil {
		t.Fatalf("RawAssistantContent should be cleared after ID rewrite")
	}
}
