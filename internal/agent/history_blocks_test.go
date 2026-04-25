package agent

import (
	"strings"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

func TestBuildHistoryBlocks_GroupsToolChainAtomically(t *testing.T) {
	msgs := []providers.Message{
		{Role: "user", Content: "u1"},
		{
			Role: "assistant",
			ToolCalls: []providers.ToolCall{{
				ID:        "call_1",
				Name:      "search_query",
				Arguments: map[string]any{"q": "news"},
			}},
		},
		{Role: "tool", ToolCallID: "call_1", Content: "result"},
		{Role: "assistant", Content: "after tool"},
		{Role: "user", Content: "u2"},
	}

	blocks := buildHistoryBlocks(msgs)
	if len(blocks) != 3 {
		t.Fatalf("block count = %d, want 3", len(blocks))
	}
	if blocks[1].Kind != historyBlockToolChain {
		t.Fatalf("block[1].Kind = %q, want %q", blocks[1].Kind, historyBlockToolChain)
	}
	if blocks[1].Start != 1 || blocks[1].End != 4 {
		t.Fatalf("tool chain bounds = [%d,%d), want [1,4)", blocks[1].Start, blocks[1].End)
	}
	if len(blocks[1].Messages) != 3 {
		t.Fatalf("tool chain message count = %d, want 3", len(blocks[1].Messages))
	}
}

func TestHistorySplitIndexByBlocks_DoesNotSplitToolChain(t *testing.T) {
	msgs := []providers.Message{
		{Role: "user", Content: "u1"},
		{Role: "assistant", Content: "a1"},
		{
			Role: "assistant",
			ToolCalls: []providers.ToolCall{{
				ID:        "call_1",
				Name:      "search_query",
				Arguments: map[string]any{"q": "news"},
			}},
		},
		{Role: "tool", ToolCallID: "call_1", Content: "result"},
		{Role: "assistant", Content: "after tool"},
		{Role: "user", Content: "u2"},
		{Role: "assistant", Content: "a2"},
	}

	splitIdx := historySplitIndexByBlocks(msgs, 4, 0)
	if splitIdx != 2 {
		t.Fatalf("splitIdx = %d, want 2", splitIdx)
	}
}

func TestRenderMessagesForCompaction_RendersToolChain(t *testing.T) {
	msgs := []providers.Message{
		{
			Role: "assistant",
			ToolCalls: []providers.ToolCall{{
				ID:        "call_1",
				Name:      "search_query",
				Arguments: map[string]any{"q": "news"},
			}},
		},
		{Role: "tool", ToolCallID: "call_1", Content: "result"},
		{Role: "assistant", Content: "after tool"},
	}

	rendered := renderMessagesForCompaction(msgs)
	for _, needle := range []string{
		"assistant_tool_use[call_1]: search_query",
		"tool_result[call_1]: result",
		"assistant_after_tool: after tool",
	} {
		if !strings.Contains(rendered, needle) {
			t.Fatalf("rendered compaction text missing %q: %q", needle, rendered)
		}
	}
}
