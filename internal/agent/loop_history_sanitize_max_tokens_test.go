package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

// nopSessionStore is a minimal no-op implementation of store.SessionStore
// for testing maybeSummarize without a real database.
// All methods return zero values except GetHistory and GetLastPromptTokens,
// which return controlled fixture data.
type nopSessionStore struct {
	history          []providers.Message
	lastPromptTokens int
	lastMsgCount     int
	setHistoryCalls  [][]providers.Message
	summary          string
	session          *store.SessionData
	compactionCount  int
	metadata         map[string]string
}

// SessionCoreStore methods
func (n *nopSessionStore) GetOrCreate(_ context.Context, _ string) *store.SessionData {
	if n.session == nil {
		n.session = &store.SessionData{}
	}
	return n.session
}
func (n *nopSessionStore) Get(_ context.Context, _ string) *store.SessionData {
	return n.session
}
func (n *nopSessionStore) AddMessage(_ context.Context, _ string, _ providers.Message) {}
func (n *nopSessionStore) GetHistory(_ context.Context, _ string) []providers.Message {
	return n.history
}
func (n *nopSessionStore) GetSummary(_ context.Context, _ string) string { return n.summary }
func (n *nopSessionStore) SetSummary(_ context.Context, _, summary string) {
	n.summary = summary
	if n.session != nil {
		n.session.Summary = summary
	}
}
func (n *nopSessionStore) GetLabel(_ context.Context, _ string) string                     { return "" }
func (n *nopSessionStore) SetLabel(_ context.Context, _, _ string)                         {}
func (n *nopSessionStore) SetAgentInfo(_ context.Context, _ string, _ uuid.UUID, _ string) {}
func (n *nopSessionStore) TruncateHistory(_ context.Context, _ string, _ int)              {}
func (n *nopSessionStore) SetHistory(_ context.Context, _ string, history []providers.Message) {
	n.history = append([]providers.Message(nil), history...)
	snapshot := append([]providers.Message(nil), history...)
	n.setHistoryCalls = append(n.setHistoryCalls, snapshot)
	if n.session != nil {
		n.session.ContextMessages = append([]providers.Message(nil), history...)
	}
}
func (n *nopSessionStore) Reset(_ context.Context, _ string)        {}
func (n *nopSessionStore) Delete(_ context.Context, _ string) error { return nil }
func (n *nopSessionStore) Save(_ context.Context, _ string) error {
	if n.session != nil {
		n.session.ContextMessages = append([]providers.Message(nil), n.history...)
		n.session.Summary = n.summary
		n.session.CompactionCount = n.compactionCount
		if len(n.metadata) > 0 {
			n.session.Metadata = make(map[string]string, len(n.metadata))
			for k, v := range n.metadata {
				n.session.Metadata[k] = v
			}
		}
	}
	return nil
}

// SessionMetadataStore methods
func (n *nopSessionStore) UpdateMetadata(_ context.Context, _, _, _, _ string)      {}
func (n *nopSessionStore) AccumulateTokens(_ context.Context, _ string, _, _ int64) {}
func (n *nopSessionStore) IncrementCompaction(_ context.Context, _ string) {
	n.compactionCount++
	if n.session != nil {
		n.session.CompactionCount = n.compactionCount
	}
}
func (n *nopSessionStore) GetCompactionCount(_ context.Context, _ string) int {
	return n.compactionCount
}
func (n *nopSessionStore) GetMemoryFlushCompactionCount(_ context.Context, _ string) int { return 0 }
func (n *nopSessionStore) SetMemoryFlushDone(_ context.Context, _ string)                {}
func (n *nopSessionStore) GetSessionMetadata(_ context.Context, _ string) map[string]string {
	return n.metadata
}
func (n *nopSessionStore) SetSessionMetadata(_ context.Context, _ string, metadata map[string]string) {
	if len(metadata) == 0 {
		return
	}
	if n.metadata == nil {
		n.metadata = make(map[string]string, len(metadata))
	}
	for k, v := range metadata {
		n.metadata[k] = v
	}
	if n.session != nil {
		if n.session.Metadata == nil {
			n.session.Metadata = make(map[string]string, len(metadata))
		}
		for k, v := range metadata {
			n.session.Metadata[k] = v
		}
	}
}
func (n *nopSessionStore) DeleteSessionMetadataKeys(_ context.Context, _ string, _ []string) {}
func (n *nopSessionStore) SetSpawnInfo(_ context.Context, _, _ string, _ int)                {}
func (n *nopSessionStore) SetContextWindow(_ context.Context, _ string, _ int)               {}
func (n *nopSessionStore) GetContextWindow(_ context.Context, _ string) int                  { return 0 }
func (n *nopSessionStore) SetLastPromptTokens(_ context.Context, _ string, _, _ int)         {}
func (n *nopSessionStore) GetLastPromptTokens(_ context.Context, _ string) (int, int) {
	return n.lastPromptTokens, n.lastMsgCount
}

// SessionListingStore methods
func (n *nopSessionStore) List(_ context.Context, _ string) []store.SessionInfo { return nil }
func (n *nopSessionStore) ListPaged(_ context.Context, _ store.SessionListOpts) store.SessionListResult {
	return store.SessionListResult{Sessions: []store.SessionInfo{}}
}
func (n *nopSessionStore) ListPagedRich(_ context.Context, _ store.SessionListOpts) store.SessionListRichResult {
	return store.SessionListRichResult{Sessions: []store.SessionInfoRich{}}
}
func (n *nopSessionStore) LastUsedChannel(_ context.Context, _ string) (string, string) {
	return "", ""
}

// signallingProvider wraps capturingProvider and signals a channel when Chat is called.
type signallingProvider struct {
	capturingProvider
	done chan struct{}
}

func (s *signallingProvider) Chat(ctx context.Context, req providers.ChatRequest) (*providers.ChatResponse, error) {
	resp, err := s.capturingProvider.Chat(ctx, req)
	select {
	case s.done <- struct{}{}:
	default:
	}
	return resp, err
}

// TestMaybeSummarize_MaxTokensDynamic verifies that maybeSummarize passes
// max_tokens == dynamicSummaryMax(estimatedInputTokens) to the provider.
func TestMaybeSummarize_MaxTokensDynamic(t *testing.T) {
	const contextWindow = 40000

	// Build history large enough to exceed the compaction threshold.
	// threshold = contextWindow * DefaultHistoryShare = 10000 * 0.85 = 8500.
	// EstimateTokens uses ~4 chars/token; 9000 tokens * 4 = 36000 chars of content.
	// Use 5 user-assistant pairs each carrying ~9000 chars so EstimateTokens > threshold.
	longContent := makeLongString(9000)
	history := make([]providers.Message, 10)
	for i := range history {
		if i%2 == 0 {
			history[i] = providers.Message{Role: "user", Content: longContent}
		} else {
			history[i] = providers.Message{Role: "assistant", Content: longContent}
		}
	}

	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "compaction summary"},
		done:              done,
	}

	sessions := &nopSessionStore{
		history:          history,
		lastPromptTokens: 0, // no calibration → falls back to EstimateTokens
		lastMsgCount:     0,
		session: &store.SessionData{
			ContextMessages: append([]providers.Message(nil), history...),
			ContextWindow:   contextWindow,
		},
	}

	loop := &Loop{
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: contextWindow,
		sessions:      sessions,
		// hasMemory = false → shouldRunMemoryFlush returns false (skip memory flush)
		hasMemory: false,
		// compactionCfg nil → uses DefaultHistoryShare (0.85), keepLast=4
		compactionCfg: nil,
		// tokenCounter nil → estimateSummaryInputTokens uses rune/3 fallback
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	// Wait for background goroutine to call provider.Chat (up to 5s).
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	if len(sp.captured) == 0 {
		t.Fatal("provider.Chat was not called")
	}

	req := sp.captured[0]
	maxTokensRaw, ok := req.Options["max_tokens"]
	if !ok {
		t.Fatal("Options[\"max_tokens\"] not set in ChatRequest from maybeSummarize")
	}

	maxTokens, ok := maxTokensRaw.(int)
	if !ok {
		t.Fatalf("Options[\"max_tokens\"] type = %T, want int", maxTokensRaw)
	}

	expectedIn := loop.countCompactionPromptTokens(req.Messages[0].Content)
	wantMax := dynamicSummaryMax(expectedIn)
	if maxTokens != wantMax {
		t.Errorf("max_tokens = %d, want %d (dynamicSummaryMax(%d))", maxTokens, wantMax, expectedIn)
	}
}

func TestMaybeSummarize_TrimsCompactionRequestToFitContextWindow(t *testing.T) {
	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "compaction summary"},
		done:              done,
	}

	longContent := makeLongString(12000)
	history := make([]providers.Message, 8)
	for i := range history {
		if i%2 == 0 {
			history[i] = providers.Message{Role: "user", Content: longContent}
		} else {
			history[i] = providers.Message{Role: "assistant", Content: longContent}
		}
	}

	sessions := &nopSessionStore{
		history: history,
		session: &store.SessionData{
			ContextMessages: append([]providers.Message(nil), history...),
			ContextWindow:   40_000,
		},
	}

	loop := &Loop{
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: 40_000,
		sessions:      sessions,
		hasMemory:     false,
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	if len(sp.captured) == 0 {
		t.Fatal("provider.Chat was not called")
	}

	req := sp.captured[0]
	inputTokens := loop.countCompactionPromptTokens(req.Messages[0].Content)
	maxTokens, _ := req.Options["max_tokens"].(int)
	if got := inputTokens + maxTokens + compactionRequestSafetyBufferTokens; got > 40_000 {
		t.Fatalf("compaction request budget = %d, want <= 40000", got)
	}
}

func TestMaybeSummarize_KeepsToolChainAtomic(t *testing.T) {
	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "summarized tool work"},
		done:              done,
	}

	toolID := "call_879"
	history := []providers.Message{
		{Role: "user", Content: makeLongString(12000)},
		{
			Role:    "assistant",
			Content: "",
			ToolCalls: []providers.ToolCall{{
				ID:        toolID,
				Name:      "search_query",
				Arguments: map[string]any{"q": "latest news"},
			}},
		},
		{Role: "tool", Content: "tool payload", ToolCallID: toolID},
		{Role: "assistant", Content: "根据工具结果继续"},
		{Role: "user", Content: "继续"},
		{Role: "assistant", Content: "收到"},
	}

	sessions := &nopSessionStore{
		history:          history,
		lastPromptTokens: 0,
		lastMsgCount:     0,
		session: &store.SessionData{
			ContextMessages: append([]providers.Message(nil), history...),
			ContextWindow:   10_000,
		},
	}

	loop := &Loop{
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: 10_000,
		sessions:      sessions,
		hasMemory:     false,
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(sessions.setHistoryCalls) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(sessions.setHistoryCalls) == 0 {
		t.Fatal("expected SetHistory to be called")
	}

	got := sessions.setHistoryCalls[len(sessions.setHistoryCalls)-1]
	if len(got) != 5 {
		t.Fatalf("kept history length = %d, want 5", len(got))
	}
	if got[0].Role != "assistant" || len(got[0].ToolCalls) != 1 || got[0].ToolCalls[0].ID != toolID {
		t.Fatalf("kept history starts at wrong boundary: %#v", got[0])
	}
	if got[1].Role != "tool" || got[1].ToolCallID != toolID {
		t.Fatalf("kept history lost tool result pairing: %#v", got[1])
	}
	if got[2].Role != "assistant" || got[2].Content != "根据工具结果继续" {
		t.Fatalf("kept history lost post-tool assistant reply: %#v", got[2])
	}
	if got[3].Role != "user" || got[3].Content != "继续" {
		t.Fatalf("kept history user boundary mismatch: %#v", got[3])
	}
	if got[4].Role != "assistant" || got[4].Content != "收到" {
		t.Fatalf("kept history final assistant mismatch: %#v", got[4])
	}

	if len(sp.captured) != 1 {
		t.Fatalf("provider.Chat called %d time(s), want 1", len(sp.captured))
	}
	prompt := sp.captured[0].Messages[0].Content
	inPrompt := strings.Contains(prompt, "assistant_tool_use["+toolID+"]") ||
		strings.Contains(prompt, "tool_result["+toolID+"]") ||
		strings.Contains(prompt, "assistant_after_tool: 根据工具结果继续")
	inKept := len(got) >= 3 &&
		got[0].Role == "assistant" && len(got[0].ToolCalls) == 1 && got[0].ToolCalls[0].ID == toolID &&
		got[1].Role == "tool" && got[1].ToolCallID == toolID &&
		got[2].Role == "assistant" && got[2].Content == "根据工具结果继续"
	if inPrompt == inKept {
		t.Fatalf("tool chain must be either summarized or kept atomically, prompt=%q kept=%#v", prompt, got)
	}
}

func TestMaybeSummarize_UsesPersistedSessionUsageWhenAvailable(t *testing.T) {
	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "compaction summary"},
		done:              done,
	}

	history := []providers.Message{
		{Role: "user", Content: "short"},
		{Role: "assistant", Content: "reply"},
		{Role: "user", Content: "more"},
		{Role: "assistant", Content: "more reply"},
		{Role: "user", Content: "extra"},
		{Role: "assistant", Content: "extra reply"},
	}

	sessions := &nopSessionStore{
		history:          history,
		lastPromptTokens: 10,
		lastMsgCount:     2,
		session: &store.SessionData{
			ContextMessages: []providers.Message{
				{Role: "user", Content: strings.Repeat("x", 120_000)},
			},
			ContextWindow: 40_000,
		},
	}

	loop := &Loop{
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: 40_000,
		sessions:      sessions,
		hasMemory:     false,
		compactionCfg: nil,
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	if len(sp.captured) == 0 {
		t.Fatal("provider.Chat was not called")
	}
}

func TestMaybeSummarize_EmitsSessionCompactedUsage(t *testing.T) {
	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "compaction summary"},
		done:              done,
	}
	events := make(chan AgentEvent, 1)

	history := []providers.Message{
		{Role: "user", Content: makeLongString(12000)},
		{Role: "assistant", Content: makeLongString(12000)},
		{Role: "user", Content: makeLongString(12000)},
		{Role: "assistant", Content: makeLongString(12000)},
		{Role: "user", Content: "keep user"},
		{Role: "assistant", Content: "keep assistant"},
	}

	sessions := &nopSessionStore{
		history: history,
		session: &store.SessionData{
			ContextWindow: 10_000,
		},
	}

	loop := &Loop{
		id:            "agent-live",
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: 10_000,
		sessions:      sessions,
		hasMemory:     false,
		onEvent: func(event AgentEvent) {
			if event.Type == protocol.AgentEventSessionCompacted {
				select {
				case events <- event:
				default:
				}
			}
		},
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	var event AgentEvent
	select {
	case event = <-events:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for session.compacted event")
	}

	if event.AgentID != "agent-live" {
		t.Fatalf("event.AgentID = %q, want %q", event.AgentID, "agent-live")
	}
	if event.SessionKey != "test-session-key" {
		t.Fatalf("event.SessionKey = %q, want %q", event.SessionKey, "test-session-key")
	}

	payload, ok := event.Payload.(map[string]any)
	if !ok {
		t.Fatalf("event.Payload type = %T, want map[string]any", event.Payload)
	}
	usage, ok := payload["usage"].(store.SessionUsageStats)
	if !ok {
		t.Fatalf("payload[\"usage\"] type = %T, want store.SessionUsageStats", payload["usage"])
	}
	if usage.EstimatedTokens <= 0 {
		t.Fatalf("usage.EstimatedTokens = %d, want > 0", usage.EstimatedTokens)
	}
	if usage.ContextWindow != 10_000 {
		t.Fatalf("usage.ContextWindow = %d, want %d", usage.ContextWindow, 10_000)
	}
	if usage.CompactionCount != 1 {
		t.Fatalf("usage.CompactionCount = %d, want 1", usage.CompactionCount)
	}
	if usage.LastCompactionAt == "" {
		t.Fatal("usage.LastCompactionAt is empty")
	}
}

func TestMaybeSummarize_RespectsReserveTokensFloorBudget(t *testing.T) {
	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "compaction summary"},
		done:              done,
	}

	long := makeLongString(6000)
	history := []providers.Message{
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
	}

	const contextWindow = 40_000
	const maxTokens = 2_000
	const reserveTokens = 20_000
	shareThreshold := int(float64(contextWindow) * 0.85)
	budgetThreshold := contextWindow - maxTokens - reserveTokens
	initialUsage := store.EstimateSessionUsageTokens(history, "")
	if initialUsage <= budgetThreshold || initialUsage >= shareThreshold {
		t.Fatalf("test fixture invalid: initialUsage = %d, want in (%d, %d)", initialUsage, budgetThreshold, shareThreshold)
	}

	sessions := &nopSessionStore{
		history:          history,
		lastPromptTokens: EstimateHistoryTokens(history),
		lastMsgCount:     len(history),
		session: &store.SessionData{
			ContextMessages: append([]providers.Message(nil), history...),
			ContextWindow:   contextWindow,
		},
	}

	loop := &Loop{
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: contextWindow,
		maxTokens:     maxTokens,
		sessions:      sessions,
		hasMemory:     false,
		compactionCfg: &config.CompactionConfig{
			ReserveTokensFloor: reserveTokens,
			MaxHistoryShare:    0.85,
		},
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(sessions.setHistoryCalls) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(sessions.setHistoryCalls) == 0 {
		t.Fatal("expected SetHistory to be called")
	}

	got := store.EstimateSessionUsageTokens(sessions.history, sessions.summary)
	if got > budgetThreshold {
		t.Fatalf("estimated compacted usage = %d, want <= reserve-aware threshold %d", got, budgetThreshold)
	}
}

func TestMaybeSummarize_TrimsOversizedKeptSuffixAfterCompaction(t *testing.T) {
	done := make(chan struct{}, 1)
	sp := &signallingProvider{
		capturingProvider: capturingProvider{response: "compaction summary"},
		done:              done,
	}

	// Old prefix is large enough to trigger compaction. The kept suffix is also
	// intentionally huge, so summarizing the prefix alone is insufficient.
	long := makeLongString(12000)
	history := []providers.Message{
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
		{Role: "user", Content: long},
		{Role: "assistant", Content: long},
	}

	sessions := &nopSessionStore{
		history: history,
		session: &store.SessionData{
			ContextMessages: append([]providers.Message(nil), history...),
			ContextWindow:   40_000,
		},
	}

	loop := &Loop{
		provider:      sp,
		model:         "claude-3-5-sonnet",
		contextWindow: 40_000,
		sessions:      sessions,
		hasMemory:     false,
	}

	loop.maybeSummarize(context.Background(), "test-session-key")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for maybeSummarize to call provider.Chat")
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(sessions.setHistoryCalls) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(sessions.setHistoryCalls) == 0 {
		t.Fatal("expected SetHistory to be called")
	}

	finalHistory := sessions.history
	finalSummary := sessions.summary
	threshold := int(float64(40_000) * config.DefaultHistoryShare)
	got := store.EstimateSessionUsageTokens(finalHistory, finalSummary)
	if got > threshold {
		t.Fatalf("estimated compacted usage = %d, want <= threshold %d", got, threshold)
	}
}

// makeLongString returns a string of n ASCII characters ('a').
func makeLongString(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return string(b)
}
