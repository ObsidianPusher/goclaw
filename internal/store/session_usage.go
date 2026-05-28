package store

import (
	"encoding/json"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

const (
	// SessionUsageFixedOverheadTokens approximates system prompt, tools, and
	// transport framing overhead so UI usage remains conservative after compaction.
	SessionUsageFixedOverheadTokens = 12000

	// SessionMetadataKeyLastCompactionAt stores the last persisted compaction time.
	SessionMetadataKeyLastCompactionAt = "last_compaction_at"
	// SessionMetadataKeyContextWindow persists the effective context window used by the session.
	SessionMetadataKeyContextWindow = "context_window"
	// SessionMetadataKeyLastPromptTokens stores the previous prompt token high-watermark.
	SessionMetadataKeyLastPromptTokens = "last_prompt_tokens"
	// SessionMetadataKeyLastMessageCount stores the message count used for the previous prompt.
	SessionMetadataKeyLastMessageCount = "last_message_count"
	// SessionMetadataKeyWorkspacePath stores the resolved workspace path used by the session.
	SessionMetadataKeyWorkspacePath = "workspace_path"
)

// SessionUsageStats is the single source of truth for persisted context usage.
type SessionUsageStats struct {
	EstimatedTokens  int    `json:"estimatedTokens"`
	ContextWindow    int    `json:"contextWindow,omitempty"`
	CompactionCount  int    `json:"compactionCount,omitempty"`
	LastCompactionAt string `json:"lastCompactionAt,omitempty"`
}

// EstimateSessionUsageTokens computes the current persisted context footprint.
// It intentionally ignores last_prompt_tokens so compacted history drops immediately.
func EstimateSessionUsageTokens(messages []providers.Message, summary string) int {
	encodedMessages, err := json.Marshal(messages)
	if err != nil {
		encodedMessages = []byte("[]")
	}
	estimated := (len(encodedMessages) + len(summary)) / 4
	return estimated + SessionUsageFixedOverheadTokens
}

// BuildSessionUsageStats derives UI-facing usage data from the persisted session state.
func BuildSessionUsageStats(session *SessionData) SessionUsageStats {
	if session == nil {
		return SessionUsageStats{}
	}

	messages := session.ContextMessages
	if len(messages) == 0 {
		messages = session.Messages
	}

	stats := SessionUsageStats{
		EstimatedTokens: EstimateSessionUsageTokens(messages, session.Summary),
		ContextWindow:   session.ContextWindow,
		CompactionCount: session.CompactionCount,
	}
	if session.Metadata != nil {
		if stats.LastCompactionAt == "" {
			stats.LastCompactionAt = session.Metadata[SessionMetadataKeyLastCompactionAt]
		}
	}
	return stats
}
