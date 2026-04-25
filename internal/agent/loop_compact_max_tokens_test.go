package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

// capturingProvider records every ChatRequest passed to Chat.
// Distinct from stubProvider in intent_classify_test.go (that one ignores the request).
type capturingProvider struct {
	captured []providers.ChatRequest
	response string
}

func (c *capturingProvider) Chat(_ context.Context, req providers.ChatRequest) (*providers.ChatResponse, error) {
	c.captured = append(c.captured, req)
	return &providers.ChatResponse{Content: c.response}, nil
}
func (c *capturingProvider) ChatStream(_ context.Context, req providers.ChatRequest, _ func(providers.StreamChunk)) (*providers.ChatResponse, error) {
	c.captured = append(c.captured, req)
	return &providers.ChatResponse{Content: c.response}, nil
}
func (c *capturingProvider) DefaultModel() string { return "capturing-model" }
func (c *capturingProvider) Name() string         { return "capturing" }

// TestCompactMessagesInPlace_MaxTokensDynamic verifies that compactMessagesInPlace
// passes max_tokens == dynamicSummaryMax(estimatedInputTokens) to the provider.
func TestCompactMessagesInPlace_MaxTokensDynamic(t *testing.T) {
	cap := &capturingProvider{response: "Summary of conversation."}

	loop := &Loop{
		provider: cap,
		model:    "claude-3-5-sonnet",
		// tokenCounter nil → estimateSummaryInputTokens uses rune/3 fallback
	}

	// Build 10 dummy messages (>= 6 required by compactMessagesInPlace).
	msgs := make([]providers.Message, 10)
	for i := range msgs {
		if i%2 == 0 {
			msgs[i] = providers.Message{Role: "user", Content: "user message"}
		} else {
			msgs[i] = providers.Message{Role: "assistant", Content: "assistant reply"}
		}
	}

	result := loop.compactMessagesInPlace(context.Background(), msgs)
	if result == nil {
		t.Fatal("compactMessagesInPlace returned nil; expected compaction to succeed")
	}

	if len(cap.captured) != 1 {
		t.Fatalf("provider.Chat called %d time(s), want 1", len(cap.captured))
	}

	req := cap.captured[0]
	maxTokensRaw, ok := req.Options["max_tokens"]
	if !ok {
		t.Fatal("Options[\"max_tokens\"] not set in ChatRequest")
	}

	maxTokens, ok := maxTokensRaw.(int)
	if !ok {
		t.Fatalf("Options[\"max_tokens\"] type = %T, want int", maxTokensRaw)
	}

	// Compute expected using the same formula the implementation uses.
	// With keepCount=4 and 10 messages, splitIdx=6 (first 6 messages summarised).
	// tokenCounter nil → rune/3 fallback.
	expectedIn := loop.estimateSummaryInputTokens(msgs[:6])
	wantMax := dynamicSummaryMax(expectedIn)
	if maxTokens != wantMax {
		t.Errorf("max_tokens = %d, want %d (dynamicSummaryMax(%d))", maxTokens, wantMax, expectedIn)
	}
}

func TestCompactMessagesInPlace_SummarizesWholeToolChain(t *testing.T) {
	cap := &capturingProvider{response: "Summary of conversation."}

	loop := &Loop{
		provider: cap,
		model:    "claude-3-5-sonnet",
	}

	toolID := "call_879"
	msgs := []providers.Message{
		{Role: "user", Content: "旧问题1"},
		{Role: "assistant", Content: "旧回答1"},
		{Role: "user", Content: "旧问题2"},
		{
			Role:    "assistant",
			Content: "",
			ToolCalls: []providers.ToolCall{{
				ID:        toolID,
				Name:      "search_query",
				Arguments: map[string]any{"q": "war news"},
			}},
		},
		{Role: "tool", Content: "tool result payload", ToolCallID: toolID},
		{Role: "assistant", Content: "根据工具结果继续"},
		{Role: "user", Content: "最近一条用户消息"},
		{Role: "assistant", Content: "最近一条助手消息"},
		{Role: "user", Content: "最后一条用户消息"},
		{Role: "assistant", Content: "最后一条助手消息"},
	}

	result := loop.compactMessagesInPlace(context.Background(), msgs)
	if result == nil {
		t.Fatal("compactMessagesInPlace returned nil; expected compaction to succeed")
	}

	if len(cap.captured) != 1 {
		t.Fatalf("provider.Chat called %d time(s), want 1", len(cap.captured))
	}
	prompt := cap.captured[0].Messages[0].Content
	if !strings.Contains(prompt, "assistant_tool_use["+toolID+"]") {
		t.Fatalf("summary prompt missing assistant tool_use block: %q", prompt)
	}
	if !strings.Contains(prompt, "tool_result["+toolID+"]") {
		t.Fatalf("summary prompt missing tool result block: %q", prompt)
	}
	if !strings.Contains(prompt, "assistant_after_tool: 根据工具结果继续") {
		t.Fatalf("summary prompt missing assistant follow-up: %q", prompt)
	}

	for _, msg := range result[1:] {
		if msg.Role == "tool" && msg.ToolCallID == toolID {
			t.Fatalf("compacted result retained split tool_result block: %#v", msg)
		}
	}
}
