package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// MemoryListTool lists memory documents visible to the current agent scope.
type MemoryListTool struct {
	memStore store.MemoryStore
}

func NewMemoryListTool() *MemoryListTool { return &MemoryListTool{} }

func (t *MemoryListTool) SetMemoryStore(ms store.MemoryStore) { t.memStore = ms }

func (t *MemoryListTool) Name() string { return "memory_list" }

func (t *MemoryListTool) Description() string {
	return "List memory documents available in the global shared memory namespace so the agent can inspect what is stored before reading or editing."
}

func (t *MemoryListTool) Parameters() map[string]any {
	return map[string]any{
		"type":       "object",
		"properties": map[string]any{},
	}
}

func (t *MemoryListTool) Execute(ctx context.Context, _ map[string]any) *Result {
	agentID := store.AgentIDFromContext(ctx)
	if t.memStore == nil || agentID == uuid.Nil {
		return ErrorResult("memory system not available")
	}

	userID := store.MemoryUserID(ctx)
	entries, err := t.memStore.ListDocuments(ctx, agentID.String(), userID)
	if err != nil {
		return ErrorResult(fmt.Sprintf("memory list failed: %v", err))
	}
	entries = filterDreamingDocuments(entries)
	if entries == nil {
		entries = []store.DocumentInfo{}
	}

	data, _ := json.MarshalIndent(map[string]any{
		"count":     len(entries),
		"documents": entries,
	}, "", "  ")
	return NewResult(string(data))
}

// MemoryPutTool creates or updates a memory document and reindexes it.
type MemoryPutTool struct {
	memStore store.MemoryStore
}

func NewMemoryPutTool() *MemoryPutTool { return &MemoryPutTool{} }

func (t *MemoryPutTool) SetMemoryStore(ms store.MemoryStore) { t.memStore = ms }

func (t *MemoryPutTool) Name() string { return "memory_put" }

func (t *MemoryPutTool) Description() string {
	return "Create or update a memory document by path, then reindex it so future memory_search calls can retrieve the updated content."
}

func (t *MemoryPutTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Relative memory document path (for example MEMORY.md or memory/notes.md)",
			},
			"content": map[string]any{
				"type":        "string",
				"description": "Full document content to store",
			},
		},
		"required": []string{"path", "content"},
	}
}

func (t *MemoryPutTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	content, _ := args["content"].(string)
	if path == "" {
		return ErrorResult("path parameter is required")
	}
	if content == "" {
		return ErrorResult("content parameter is required")
	}
	if err := rejectDreamingPath(path); err != nil {
		return ErrorResult(err.Error())
	}

	agentID := store.AgentIDFromContext(ctx)
	if t.memStore == nil || agentID == uuid.Nil {
		return ErrorResult("memory system not available")
	}

	now := time.Now().UTC()

	userID := store.MemoryUserID(ctx)
	if err := t.memStore.PutDocument(ctx, agentID.String(), userID, path, content); err != nil {
		return ErrorResult(fmt.Sprintf("memory put failed: %v", err))
	}
	if err := t.memStore.IndexDocument(ctx, agentID.String(), userID, path); err != nil {
		// Persisted successfully; indexing failure should be surfaced but not
		// treated as a hard write failure.
		return ErrorResult(fmt.Sprintf("memory stored but indexing failed: %v", err))
	}

	data, _ := json.MarshalIndent(map[string]any{
		"status":     "ok",
		"path":       path,
		"indexed":    true,
		"updated_at": now.Format(time.RFC3339),
	}, "", "  ")
	return NewResult(string(data))
}

func filterDreamingDocuments(entries []store.DocumentInfo) []store.DocumentInfo {
	if len(entries) == 0 {
		return entries
	}
	filtered := entries[:0]
	for _, entry := range entries {
		if isDreamingPath(entry.Path) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

// MemoryDeleteTool removes a memory document and its indexed chunks.
type MemoryDeleteTool struct {
	memStore store.MemoryStore
}

func NewMemoryDeleteTool() *MemoryDeleteTool { return &MemoryDeleteTool{} }

func (t *MemoryDeleteTool) SetMemoryStore(ms store.MemoryStore) { t.memStore = ms }

func (t *MemoryDeleteTool) Name() string { return "memory_delete" }

func (t *MemoryDeleteTool) Description() string {
	return "Delete a memory document by path from the global shared memory namespace."
}

func (t *MemoryDeleteTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Relative memory document path to delete",
			},
		},
		"required": []string{"path"},
	}
}

func (t *MemoryDeleteTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	if path == "" {
		return ErrorResult("path parameter is required")
	}
	if err := rejectDreamingPath(path); err != nil {
		return ErrorResult(err.Error())
	}

	agentID := store.AgentIDFromContext(ctx)
	if t.memStore == nil || agentID == uuid.Nil {
		return ErrorResult("memory system not available")
	}

	userID := store.MemoryUserID(ctx)
	if err := t.memStore.DeleteDocument(ctx, agentID.String(), userID, path); err != nil {
		return ErrorResult(fmt.Sprintf("memory delete failed: %v", err))
	}

	data, _ := json.MarshalIndent(map[string]any{
		"status": "deleted",
		"path":   path,
	}, "", "  ")
	return NewResult(string(data))
}
