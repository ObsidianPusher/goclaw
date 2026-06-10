//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestBuildFTSQuery_TrigramPhrase(t *testing.T) {
	got := buildFTSQuery(`hello "world"`)
	want := `"hello ""world"""`
	if got != want {
		t.Fatalf("buildFTSQuery = %q, want %q", got, want)
	}
}

func TestSQLiteMemorySearch_ShortQueryUsesLikeFallback(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	mem := NewSQLiteMemoryStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)
	agentID := uuid.NewString()
	if _, err := db.Exec(`
		INSERT INTO agents (id, tenant_id, agent_key, display_name, provider, model, agent_type, owner_id)
		VALUES (?, ?, 'agent-a', 'Agent A', 'test', 'test', 'predefined', 'owner-1')
	`, agentID, store.MasterTenantID.String()); err != nil {
		t.Fatalf("insert agent: %v", err)
	}

	if err := mem.PutDocument(ctx, agentID, "", "notes/short.txt", "ab"); err != nil {
		t.Fatalf("PutDocument: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "notes/short.txt"); err != nil {
		t.Fatalf("IndexDocument: %v", err)
	}

	results, err := mem.Search(ctx, "ab", agentID, "", store.MemorySearchOptions{MaxResults: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if results[0].Path != "notes/short.txt" {
		t.Fatalf("result path = %q, want notes/short.txt", results[0].Path)
	}
}

func TestSQLiteMemorySearch_RespectsRequestedMaxResults(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	mem := NewSQLiteMemoryStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)
	agentID := uuid.NewString()
	if _, err := db.Exec(`
		INSERT INTO agents (id, tenant_id, agent_key, display_name, provider, model, agent_type, owner_id)
		VALUES (?, ?, 'agent-b', 'Agent B', 'test', 'test', 'predefined', 'owner-1')
	`, agentID, store.MasterTenantID.String()); err != nil {
		t.Fatalf("insert agent: %v", err)
	}

	for i := 1; i <= 4; i++ {
		path := fmt.Sprintf("notes/doc%d.txt", i)
		content := fmt.Sprintf("shared note %d", i)
		if err := mem.PutDocument(ctx, agentID, "", path, content); err != nil {
			t.Fatalf("PutDocument %d: %v", i, err)
		}
		if err := mem.IndexDocument(ctx, agentID, "", path); err != nil {
			t.Fatalf("IndexDocument %d: %v", i, err)
		}
	}

	results, err := mem.Search(ctx, "note", agentID, "", store.MemorySearchOptions{MaxResults: 4})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 4 {
		t.Fatalf("len(results) = %d, want 4", len(results))
	}
}

func TestSQLiteMemorySearch_DualFTSTablesExist(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	for _, table := range []string{"memory_chunks_fts_precise", "memory_chunks_fts_trigram"} {
		var name string
		if err := db.QueryRow(
			`SELECT name FROM sqlite_master WHERE type='table' AND name = ? LIMIT 1`,
			table,
		).Scan(&name); err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		if name != table {
			t.Fatalf("%s missing", table)
		}
	}
}

func TestSQLiteMemorySearch_FTSAndFallbackRanking(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	mem := NewSQLiteMemoryStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)
	agentID := uuid.NewString()
	if _, err := db.Exec(`
		INSERT INTO agents (id, tenant_id, agent_key, display_name, provider, model, agent_type, owner_id)
		VALUES (?, ?, 'agent-c', 'Agent C', 'test', 'test', 'predefined', 'owner-1')
	`, agentID, store.MasterTenantID.String()); err != nil {
		t.Fatalf("insert agent: %v", err)
	}

	if err := mem.PutDocument(ctx, agentID, "", "notes/alpha.txt", "alpha beta gamma"); err != nil {
		t.Fatalf("PutDocument alpha: %v", err)
	}
	if err := mem.PutDocument(ctx, agentID, "", "notes/beta.txt", "beta beta beta"); err != nil {
		t.Fatalf("PutDocument beta: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "notes/alpha.txt"); err != nil {
		t.Fatalf("IndexDocument alpha: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "notes/beta.txt"); err != nil {
		t.Fatalf("IndexDocument beta: %v", err)
	}

	results, err := mem.Search(ctx, "alpha", agentID, "", store.MemorySearchOptions{MaxResults: 2})
	if err != nil {
		t.Fatalf("Search alpha: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("expected FTS results")
	}
	if results[0].Path != "notes/alpha.txt" {
		t.Fatalf("top result = %q, want notes/alpha.txt", results[0].Path)
	}

	shortResults, err := mem.Search(ctx, "be", agentID, "", store.MemorySearchOptions{MaxResults: 2})
	if err != nil {
		t.Fatalf("Search short: %v", err)
	}
	if len(shortResults) == 0 {
		t.Fatalf("expected LIKE fallback results")
	}
}

func TestSQLiteMemorySearch_CompressesSameDocumentResults(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	mem := NewSQLiteMemoryStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)
	agentID := uuid.NewString()
	if _, err := db.Exec(`
		INSERT INTO agents (id, tenant_id, agent_key, display_name, provider, model, agent_type, owner_id)
		VALUES (?, ?, 'agent-d', 'Agent D', 'test', 'test', 'predefined', 'owner-1')
	`, agentID, store.MasterTenantID.String()); err != nil {
		t.Fatalf("insert agent: %v", err)
	}

	content := `# Preferences
alpha setting enabled

alpha setting should remain stable

alpha workflows must be deterministic`
	if err := mem.PutDocument(ctx, agentID, "", "memory/preferences.md", content); err != nil {
		t.Fatalf("PutDocument: %v", err)
	}
	mem.UpdateChunkConfig(40, 0)
	if err := mem.IndexDocument(ctx, agentID, "", "memory/preferences.md"); err != nil {
		t.Fatalf("IndexDocument: %v", err)
	}

	results, err := mem.Search(ctx, "alpha", agentID, "", store.MemorySearchOptions{MaxResults: 5})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if results[0].Path != "memory/preferences.md" {
		t.Fatalf("path = %q", results[0].Path)
	}
}

func TestSQLiteMemorySearch_PathQueryPrefersCoreMemory(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	mem := NewSQLiteMemoryStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)
	agentID := uuid.NewString()
	if _, err := db.Exec(`
		INSERT INTO agents (id, tenant_id, agent_key, display_name, provider, model, agent_type, owner_id)
		VALUES (?, ?, 'agent-e', 'Agent E', 'test', 'test', 'predefined', 'owner-1')
	`, agentID, store.MasterTenantID.String()); err != nil {
		t.Fatalf("insert agent: %v", err)
	}

	if err := mem.PutDocument(ctx, agentID, "", "memory.md", "project mission and core memory"); err != nil {
		t.Fatalf("PutDocument memory.md: %v", err)
	}
	if err := mem.PutDocument(ctx, agentID, "", "notes/project.md", "project scratch note"); err != nil {
		t.Fatalf("PutDocument notes/project.md: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "memory.md"); err != nil {
		t.Fatalf("IndexDocument memory.md: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "notes/project.md"); err != nil {
		t.Fatalf("IndexDocument notes/project.md: %v", err)
	}

	results, err := mem.Search(ctx, "memory.md", agentID, "", store.MemorySearchOptions{MaxResults: 2})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("expected results")
	}
	if results[0].Path != "memory.md" {
		t.Fatalf("top result = %q, want memory.md", results[0].Path)
	}
}

func TestSQLiteMemoryDocuments_AreTenantGlobal(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	mem := NewSQLiteMemoryStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)

	agentA := uuid.NewString()
	agentB := uuid.NewString()
	for _, agentID := range []string{agentA, agentB} {
		if _, err := db.Exec(`
			INSERT INTO agents (id, tenant_id, agent_key, display_name, provider, model, agent_type, owner_id)
			VALUES (?, ?, ?, ?, 'test', 'test', 'predefined', 'owner-1')
		`, agentID, store.MasterTenantID.String(), agentID, agentID); err != nil {
			t.Fatalf("insert agent %s: %v", agentID, err)
		}
	}

	if err := mem.PutDocument(ctx, agentA, "user-a", "memory/shared.md", "first version"); err != nil {
		t.Fatalf("PutDocument agentA: %v", err)
	}
	if err := mem.PutDocument(ctx, agentB, "user-b", "memory/shared.md", "second version"); err != nil {
		t.Fatalf("PutDocument agentB: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentB, "user-b", "memory/shared.md"); err != nil {
		t.Fatalf("IndexDocument: %v", err)
	}

	got, err := mem.GetDocument(ctx, agentA, "user-a", "memory/shared.md")
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	if got != "second version" {
		t.Fatalf("GetDocument = %q, want second version", got)
	}

	docs, err := mem.ListDocuments(ctx, agentA, "user-a")
	if err != nil {
		t.Fatalf("ListDocuments: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("ListDocuments len = %d, want 1", len(docs))
	}
	if docs[0].Path != "memory/shared.md" {
		t.Fatalf("ListDocuments path = %q, want memory/shared.md", docs[0].Path)
	}

	results, err := mem.Search(ctx, "second", agentA, "user-a", store.MemorySearchOptions{MaxResults: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Search len = %d, want 1", len(results))
	}
	if results[0].Path != "memory/shared.md" {
		t.Fatalf("Search path = %q, want memory/shared.md", results[0].Path)
	}
}
