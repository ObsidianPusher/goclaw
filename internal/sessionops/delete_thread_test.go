package sessionops

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type testSessionStore struct {
	session *store.SessionData
}

func cloneTestMessages(msgs []providers.Message) []providers.Message {
	if len(msgs) == 0 {
		return []providers.Message{}
	}
	out := make([]providers.Message, len(msgs))
	copy(out, msgs)
	return out
}

func (s *testSessionStore) GetOrCreate(context.Context, string) *store.SessionData { return s.session }
func (s *testSessionStore) Get(context.Context, string) *store.SessionData         { return s.session }
func (s *testSessionStore) AddMessage(context.Context, string, providers.Message)  {}
func (s *testSessionStore) GetHistory(context.Context, string) []providers.Message {
	return cloneTestMessages(s.session.ContextMessages)
}
func (s *testSessionStore) GetTranscript(context.Context, string) []providers.Message {
	return cloneTestMessages(s.session.Messages)
}
func (s *testSessionStore) GetSummary(context.Context, string) string { return s.session.Summary }
func (s *testSessionStore) SetSummary(_ context.Context, _ string, summary string) {
	s.session.Summary = summary
}
func (s *testSessionStore) GetLabel(context.Context, string) string                 { return s.session.Label }
func (s *testSessionStore) SetLabel(context.Context, string, string)                {}
func (s *testSessionStore) SetAgentInfo(context.Context, string, uuid.UUID, string) {}
func (s *testSessionStore) TruncateHistory(context.Context, string, int)            {}
func (s *testSessionStore) SetHistory(_ context.Context, _ string, msgs []providers.Message) {
	s.session.ContextMessages = cloneTestMessages(msgs)
}
func (s *testSessionStore) SetTranscript(_ context.Context, _ string, msgs []providers.Message) {
	s.session.Messages = cloneTestMessages(msgs)
}
func (s *testSessionStore) Reset(context.Context, string)        {}
func (s *testSessionStore) Delete(context.Context, string) error { return nil }
func (s *testSessionStore) Save(context.Context, string) error   { return nil }
func (s *testSessionStore) UpdateMetadata(context.Context, string, string, string, string) {
}
func (s *testSessionStore) AccumulateTokens(context.Context, string, int64, int64) {}
func (s *testSessionStore) IncrementCompaction(context.Context, string)            {}
func (s *testSessionStore) GetCompactionCount(context.Context, string) int         { return 0 }
func (s *testSessionStore) GetMemoryFlushCompactionCount(context.Context, string) int {
	return 0
}
func (s *testSessionStore) SetMemoryFlushDone(context.Context, string)                   {}
func (s *testSessionStore) GetSessionMetadata(context.Context, string) map[string]string { return nil }
func (s *testSessionStore) SetSessionMetadata(context.Context, string, map[string]string) {
}
func (s *testSessionStore) DeleteSessionMetadataKeys(context.Context, string, []string) {}
func (s *testSessionStore) SetSpawnInfo(context.Context, string, string, int) {}
func (s *testSessionStore) SetContextWindow(context.Context, string, int)     {}
func (s *testSessionStore) GetContextWindow(context.Context, string) int      { return 0 }
func (s *testSessionStore) SetLastPromptTokens(context.Context, string, int, int) {
}
func (s *testSessionStore) GetLastPromptTokens(context.Context, string) (int, int) { return 0, 0 }
func (s *testSessionStore) List(context.Context, string) []store.SessionInfo       { return nil }
func (s *testSessionStore) ListPaged(context.Context, store.SessionListOpts) store.SessionListResult {
	return store.SessionListResult{}
}
func (s *testSessionStore) ListPagedRich(context.Context, store.SessionListOpts) store.SessionListRichResult {
	return store.SessionListRichResult{}
}
func (s *testSessionStore) LastUsedChannel(context.Context, string) (string, string) { return "", "" }

func TestDeleteSessionThreadOnlyRemovesTargetTurn(t *testing.T) {
	now := time.Now().UTC()
	msgs := []providers.Message{
		{Role: "user", Content: "Q1", CreatedAt: &now},
		{Role: "assistant", Content: "A1", CreatedAt: &now},
		{Role: "tool", Content: "tool-1", ToolCallID: "call-1", CreatedAt: &now},
		{Role: "assistant", Content: "A1-final", CreatedAt: &now},
		{Role: "user", Content: "Q2", CreatedAt: &now},
		{Role: "assistant", Content: "A2", CreatedAt: &now},
		{Role: "user", Content: "Q3", CreatedAt: &now},
		{Role: "assistant", Content: "A3", CreatedAt: &now},
	}

	store := &testSessionStore{
		session: &store.SessionData{
			Key:             "agent:test:ws:direct:test",
			Messages:        cloneTestMessages(msgs),
			ContextMessages: cloneTestMessages(msgs),
			Summary:         "old summary",
		},
	}

	ok := DeleteSessionThread(context.Background(), store, store.session.Key, 0)
	if !ok {
		t.Fatal("DeleteSessionThread() = false, want true")
	}

	want := []string{"Q2", "A2", "Q3", "A3"}
	if got := len(store.session.Messages); got != len(want) {
		t.Fatalf("transcript length = %d, want %d", got, len(want))
	}
	if got := len(store.session.ContextMessages); got != len(want) {
		t.Fatalf("context length = %d, want %d", got, len(want))
	}
	for i, content := range want {
		if store.session.Messages[i].Content != content {
			t.Fatalf("transcript[%d] = %q, want %q", i, store.session.Messages[i].Content, content)
		}
		if store.session.ContextMessages[i].Content != content {
			t.Fatalf("context[%d] = %q, want %q", i, store.session.ContextMessages[i].Content, content)
		}
	}
	if store.session.Summary != "" {
		t.Fatalf("summary = %q, want empty", store.session.Summary)
	}
}

func TestDeleteSessionThreadRejectsNonUserIndex(t *testing.T) {
	now := time.Now().UTC()
	msgs := []providers.Message{
		{Role: "user", Content: "Q1", CreatedAt: &now},
		{Role: "assistant", Content: "A1", CreatedAt: &now},
		{Role: "user", Content: "Q2", CreatedAt: &now},
	}

	store := &testSessionStore{
		session: &store.SessionData{
			Key:             "agent:test:ws:direct:test",
			Messages:        cloneTestMessages(msgs),
			ContextMessages: cloneTestMessages(msgs),
		},
	}

	ok := DeleteSessionThread(context.Background(), store, store.session.Key, 1)
	if ok {
		t.Fatal("DeleteSessionThread() = true, want false for assistant index")
	}
	if got := len(store.session.Messages); got != len(msgs) {
		t.Fatalf("transcript length = %d, want %d", got, len(msgs))
	}
}

func TestDeleteSessionThreadPreservesPrunedContextShape(t *testing.T) {
	now := time.Now().UTC()
	transcript := []providers.Message{
		{Role: "user", Content: "Q1", CreatedAt: &now},
		{Role: "assistant", Content: "A1", CreatedAt: &now},
		{Role: "user", Content: "Q2", CreatedAt: &now},
		{Role: "assistant", Content: "A2", CreatedAt: &now},
		{Role: "user", Content: "Q3", CreatedAt: &now},
		{Role: "assistant", Content: "A3", CreatedAt: &now},
	}
	prunedContext := []providers.Message{
		{Role: "assistant", Content: "[summary]", CreatedAt: &now},
		{Role: "user", Content: "Q2", CreatedAt: &now},
		{Role: "assistant", Content: "A2", CreatedAt: &now},
		{Role: "user", Content: "Q3", CreatedAt: &now},
		{Role: "assistant", Content: "A3", CreatedAt: &now},
	}

	store := &testSessionStore{
		session: &store.SessionData{
			Key:             "agent:test:ws:direct:test",
			Messages:        cloneTestMessages(transcript),
			ContextMessages: cloneTestMessages(prunedContext),
			Summary:         "summary that references earlier turns",
		},
	}

	ok := DeleteSessionThread(context.Background(), store, store.session.Key, 0)
	if !ok {
		t.Fatal("DeleteSessionThread() = false, want true")
	}

	if got := len(store.session.Messages); got != 4 {
		t.Fatalf("transcript length = %d, want 4", got)
	}
	if got := len(store.session.ContextMessages); got != len(prunedContext) {
		t.Fatalf("context length = %d, want %d", got, len(prunedContext))
	}
	if store.session.ContextMessages[0].Content != "[summary]" {
		t.Fatalf("context[0] = %q, want preserved summary placeholder", store.session.ContextMessages[0].Content)
	}
	if store.session.ContextMessages[1].Content != "Q2" || store.session.ContextMessages[3].Content != "Q3" {
		t.Fatalf("context after delete = %#v, want surviving pruned turns", store.session.ContextMessages)
	}
}
