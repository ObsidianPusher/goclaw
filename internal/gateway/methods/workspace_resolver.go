package methods

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// resolveSessionWorkspace resolves the effective workspace for a session.
//
// Resolution order:
// 1. Persisted session metadata workspace_path
// 2. Recompute from session agent/user identifiers
// 3. Recompute from caller-provided agent key / user ID fallback
//
// When the fallback succeeds, the workspace is persisted back to the session so
// subsequent reads do not need to recompute it.
func resolveSessionWorkspace(ctx context.Context, sessions store.SessionStore, agents store.AgentStore, cfg *config.Config, sessionKey, agentKey, userID string) string {
	if sessions == nil || sessionKey == "" {
		return ""
	}

	sess := sessions.Get(ctx, sessionKey)
	if sess == nil {
		return ""
	}
	if sess.Metadata != nil {
		if ws := strings.TrimSpace(sess.Metadata[store.SessionMetadataKeyWorkspacePath]); ws != "" {
			return config.NormalizeWorkspacePath(ws)
		}
	}

	if agents == nil || cfg == nil {
		return ""
	}

	baseWorkspace := cfg.WorkspacePath()
	if baseWorkspace == "" {
		return ""
	}

	resolvedAgentUUID := sess.AgentUUID
	if resolvedAgentUUID == uuid.Nil && agentKey != "" {
		if agentData, err := agents.GetByKey(ctx, agentKey); err == nil && agentData != nil {
			resolvedAgentUUID = agentData.ID
		}
	}
	resolvedUserID := strings.TrimSpace(sess.UserID)
	if resolvedUserID == "" {
		resolvedUserID = strings.TrimSpace(userID)
	}
	if resolvedAgentUUID == uuid.Nil || resolvedUserID == "" {
		return ""
	}

	_, effectiveWorkspace, err := agents.GetOrCreateUserProfile(ctx, resolvedAgentUUID, resolvedUserID, baseWorkspace, sess.Channel)
	if err != nil {
		slog.Debug("workspace.resolve_session_fallback_failed", "session", sessionKey, "error", err)
		return ""
	}
	effectiveWorkspace = strings.TrimSpace(effectiveWorkspace)
	if effectiveWorkspace == "" {
		return ""
	}
	effectiveWorkspace = config.NormalizeWorkspacePath(effectiveWorkspace)
	if effectiveWorkspace == "" {
		return ""
	}

	// Persist the fallback so future reads are stable.
	if sess.Metadata == nil {
		sess.Metadata = map[string]string{}
	}
	sess.Metadata[store.SessionMetadataKeyWorkspacePath] = effectiveWorkspace
	sessions.SetSessionMetadata(ctx, sessionKey, map[string]string{
		store.SessionMetadataKeyWorkspacePath: effectiveWorkspace,
	})
	if err := sessions.Save(ctx, sessionKey); err != nil {
		slog.Debug("workspace.resolve_session_fallback_persist_failed", "session", sessionKey, "error", err)
	}
	return effectiveWorkspace
}
