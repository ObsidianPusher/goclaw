package sqlitestore

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestBuildFTSQuery_UsesMultiTokenExpression(t *testing.T) {
	got := buildFTSQuery("用户决定继续全仓持有黄金ETF")
	if got == "" {
		t.Fatal("buildFTSQuery returned empty")
	}
	if strings.Contains(got, `"`) {
		t.Fatalf("buildFTSQuery should not wrap query as a phrase: %q", got)
	}
	if !strings.Contains(got, "用户") || !strings.Contains(got, "黄金") {
		t.Fatalf("buildFTSQuery should preserve Chinese tokens, got %q", got)
	}
}

func TestBuildFTSQuery_AddsPrefixForShortLatinTokens(t *testing.T) {
	got := buildFTSQuery("ET")
	if got != "et*" && got != "et* " {
		t.Fatalf("buildFTSQuery short latin token = %q, want prefix query", got)
	}
}

func TestBuildFTSTrigramQuery_NormalizesInput(t *testing.T) {
	got := buildFTSTrigramQuery("  黄金ETF  ")
	if got != "黄金etf" {
		t.Fatalf("buildFTSTrigramQuery = %q, want 黄金etf", got)
	}
}

func TestPrepareMemorySearchQuery_StripsPathSyntax(t *testing.T) {
	got := prepareMemorySearchQuery("dav/a/video WebDAV 路径 目录")
	want := "dav a video webdav 路径 目录"
	if got != want {
		t.Fatalf("prepareMemorySearchQuery = %q, want %q", got, want)
	}
}

func TestBuildFTSQuery_SafeForPathLikeInput(t *testing.T) {
	got := buildFTSQuery("dav/a/video WebDAV 路径 目录")
	if got == "" {
		t.Fatal("buildFTSQuery returned empty")
	}
	if strings.Contains(got, "/") {
		t.Fatalf("buildFTSQuery should remove path separators, got %q", got)
	}
	if !strings.Contains(got, "dav") || !strings.Contains(got, "video") {
		t.Fatalf("buildFTSQuery should keep useful tokens, got %q", got)
	}
}

func TestTokenizeMemorySearchText_SplitsChineseAndLatin(t *testing.T) {
	got := tokenizeMemorySearchText("用户决定继续全仓持有黄金ETF")
	wantContains := []string{"用户", "决定", "继续", "全仓", "持有", "黄金", "etf"}
	for _, token := range wantContains {
		found := false
		for _, gotToken := range got {
			if gotToken == token {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("tokenizeMemorySearchText missing %q in %v", token, got)
		}
	}
}

func TestSQLiteMemorySearch_ChineseTokenSearch(t *testing.T) {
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

	if err := mem.PutDocument(ctx, agentID, "", "notes/gold.md", "用户决定继续全仓持有黄金ETF"); err != nil {
		t.Fatalf("PutDocument: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "notes/gold.md"); err != nil {
		t.Fatalf("IndexDocument: %v", err)
	}

	results, err := mem.Search(ctx, "全仓黄金持有", agentID, "", store.MemorySearchOptions{MaxResults: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected Chinese FTS results")
	}
	if results[0].Path != "notes/gold.md" {
		t.Fatalf("top result = %q, want notes/gold.md", results[0].Path)
	}
}

func TestSQLiteMemorySearch_TrigramRecallForSubstring(t *testing.T) {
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

	if err := mem.PutDocument(ctx, agentID, "", "notes/alpha.txt", "alpha beta gamma"); err != nil {
		t.Fatalf("PutDocument: %v", err)
	}
	if err := mem.IndexDocument(ctx, agentID, "", "notes/alpha.txt"); err != nil {
		t.Fatalf("IndexDocument: %v", err)
	}

	results, err := mem.Search(ctx, "bet", agentID, "", store.MemorySearchOptions{MaxResults: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected trigram results")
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
		VALUES (?, ?, 'agent-c', 'Agent C', 'test', 'test', 'predefined', 'owner-1')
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

func TestSQLiteMemorySearch_PathPrefixFilter(t *testing.T) {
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

	results, err := mem.Search(ctx, "memory", agentID, "", store.MemorySearchOptions{
		MaxResults: 2,
		PathPrefix: "memory",
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected results")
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
