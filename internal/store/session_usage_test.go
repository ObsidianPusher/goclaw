package store

import (
	"strings"
	"testing"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

func TestEstimateSessionUsageTokens_UsesCurrentPersistedState(t *testing.T) {
	messages := []providers.Message{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "world"},
	}

	got := EstimateSessionUsageTokens(messages, "summary")
	if got <= SessionUsageFixedOverheadTokens {
		t.Fatalf("EstimateSessionUsageTokens = %d, want value above fixed overhead", got)
	}
}

func TestBuildSessionUsageStats_UsesSessionMetadata(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	session := &SessionData{
		Messages:        []providers.Message{{Role: "user", Content: strings.Repeat("full transcript ", 80)}},
		ContextMessages: []providers.Message{{Role: "user", Content: "hello"}},
		Summary:         "summary",
		ContextWindow:   20000,
		CompactionCount: 3,
		Metadata: map[string]string{
			SessionMetadataKeyLastCompactionAt: now,
		},
	}

	stats := BuildSessionUsageStats(session)
	if stats.ContextWindow != 20000 {
		t.Fatalf("ContextWindow = %d, want 20000", stats.ContextWindow)
	}
	if stats.CompactionCount != 3 {
		t.Fatalf("CompactionCount = %d, want 3", stats.CompactionCount)
	}
	if stats.LastCompactionAt != now {
		t.Fatalf("LastCompactionAt = %q, want %q", stats.LastCompactionAt, now)
	}
	want := EstimateSessionUsageTokens(session.ContextMessages, session.Summary)
	if stats.EstimatedTokens != want {
		t.Fatalf("EstimatedTokens = %d, want %d", stats.EstimatedTokens, want)
	}
}
