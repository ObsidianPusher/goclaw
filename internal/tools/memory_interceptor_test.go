package tools

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// mockMemoryStore is a minimal in-memory implementation of store.MemoryStore
// for unit testing the MemoryInterceptor and memory tools.
type mockMemoryStore struct {
	docs map[string]string // key: path
}

func newMockMemoryStore() *mockMemoryStore {
	return &mockMemoryStore{docs: make(map[string]string)}
}

func (m *mockMemoryStore) GetDocument(_ context.Context, _, _, path string) (string, error) {
	if v, ok := m.docs[path]; ok {
		return v, nil
	}
	return "", fmt.Errorf("not found")
}

func (m *mockMemoryStore) PutDocument(_ context.Context, _, _, path, content string) error {
	m.docs[path] = content
	return nil
}

func (m *mockMemoryStore) DeleteDocument(_ context.Context, _, _, path string) error {
	delete(m.docs, path)
	return nil
}

func (m *mockMemoryStore) ListDocuments(_ context.Context, _, _ string) ([]store.DocumentInfo, error) {
	out := make([]store.DocumentInfo, 0, len(m.docs))
	for path := range m.docs {
		out = append(out, store.DocumentInfo{Path: path})
	}
	return out, nil
}

func (m *mockMemoryStore) ListAllDocumentsGlobal(_ context.Context) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (m *mockMemoryStore) ListAllDocuments(_ context.Context, _ string) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (m *mockMemoryStore) GetDocumentDetail(_ context.Context, _, _, _ string) (*store.DocumentDetail, error) {
	return nil, nil
}
func (m *mockMemoryStore) ListChunks(_ context.Context, _, _, _ string) ([]store.ChunkInfo, error) {
	return nil, nil
}
func (m *mockMemoryStore) Search(_ context.Context, _ string, _, _ string, _ store.MemorySearchOptions) ([]store.MemorySearchResult, error) {
	return nil, nil
}
func (m *mockMemoryStore) IndexDocument(_ context.Context, _, _, _ string) error { return nil }
func (m *mockMemoryStore) IndexAll(_ context.Context, _, _ string) error         { return nil }
func (m *mockMemoryStore) SetEmbeddingProvider(_ store.EmbeddingProvider)        {}
func (m *mockMemoryStore) Close() error                                          { return nil }

func memCtx(agentID uuid.UUID, userID string) context.Context {
	ctx := context.Background()
	ctx = store.WithAgentID(ctx, agentID)
	ctx = store.WithUserID(ctx, userID)
	return ctx
}

func TestReadFile_SharedContentAcrossAgents(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	ownerID := uuid.New()
	readerID := uuid.New()

	ms.docs["MEMORY.md"] = "shared notes"

	ownerCtx := memCtx(ownerID, "user1")
	content, handled, err := mi.ReadFile(ownerCtx, "MEMORY.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if content != "shared notes" {
		t.Fatalf("expected shared notes, got %q", content)
	}

	readerCtx := memCtx(readerID, "user2")
	content, handled, err = mi.ReadFile(readerCtx, "MEMORY.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if content != "shared notes" {
		t.Fatalf("expected shared notes for any agent, got %q", content)
	}
}

func TestReadFile_NonMemoryPath(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")

	ctx := memCtx(uuid.New(), "user1")
	_, handled, err := mi.ReadFile(ctx, "README.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if handled {
		t.Fatal("expected handled=false for non-memory path")
	}
}

func TestWriteFile_SharedContentWrite(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	agentID := uuid.New()

	ctx := memCtx(agentID, "user1")
	result, err := mi.WriteFile(ctx, "MEMORY.md", "new content", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Handled {
		t.Fatal("expected handled=true")
	}
	if got, _ := ms.GetDocument(ctx, agentID.String(), "user1", "MEMORY.md"); got != "new content" {
		t.Fatalf("expected new content, got %q", got)
	}
}

func TestWriteFile_OverwritesSamePathGlobally(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	first := uuid.New()
	second := uuid.New()

	if _, err := mi.WriteFile(memCtx(first, "user1"), "MEMORY.md", "first", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := mi.WriteFile(memCtx(second, "user2"), "MEMORY.md", "second", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, _ := ms.GetDocument(context.Background(), "", "", "MEMORY.md")
	if got != "second" {
		t.Fatalf("expected latest content to win globally, got %q", got)
	}
}

func TestMemoryGet_SharedScope(t *testing.T) {
	ms := newMockMemoryStore()
	tool := NewMemoryGetTool()
	tool.SetMemoryStore(ms)

	ms.docs["MEMORY.md"] = "shared get content"

	result := tool.Execute(memCtx(uuid.New(), "user1"), map[string]any{"path": "MEMORY.md"})
	if result.IsError {
		t.Fatalf("unexpected error: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "shared get content") {
		t.Fatalf("expected shared content in result, got: %s", result.ForLLM)
	}
}

func TestMemoryGet_MissingContent(t *testing.T) {
	ms := newMockMemoryStore()
	tool := NewMemoryGetTool()
	tool.SetMemoryStore(ms)

	result := tool.Execute(memCtx(uuid.New(), "user1"), map[string]any{"path": "MEMORY.md"})
	if !result.IsError {
		t.Fatal("expected error for missing memory")
	}
}

func TestMemoryListPutDelete_Tools(t *testing.T) {
	ms := newMockMemoryStore()
	ctx := memCtx(uuid.New(), "user1")

	listTool := NewMemoryListTool()
	listTool.SetMemoryStore(ms)

	putTool := NewMemoryPutTool()
	putTool.SetMemoryStore(ms)

	deleteTool := NewMemoryDeleteTool()
	deleteTool.SetMemoryStore(ms)

	putRes := putTool.Execute(ctx, map[string]any{"path": "MEMORY.md", "content": "hello world"})
	if putRes.IsError {
		t.Fatalf("memory_put failed: %s", putRes.ForLLM)
	}
	if got, ok := ms.docs["MEMORY.md"]; !ok || got != "hello world" {
		t.Fatalf("memory_put did not persist document, got=%q ok=%v", got, ok)
	}

	listRes := listTool.Execute(ctx, nil)
	if listRes.IsError {
		t.Fatalf("memory_list failed: %s", listRes.ForLLM)
	}
	if !strings.Contains(listRes.ForLLM, "MEMORY.md") {
		t.Fatalf("memory_list output missing path: %s", listRes.ForLLM)
	}

	delRes := deleteTool.Execute(ctx, map[string]any{"path": "MEMORY.md"})
	if delRes.IsError {
		t.Fatalf("memory_delete failed: %s", delRes.ForLLM)
	}
	if _, ok := ms.docs["MEMORY.md"]; ok {
		t.Fatal("memory_delete did not remove document")
	}
}

func TestMemorySearch_SharedScope(t *testing.T) {
	ms := newMockMemoryStore()
	tool := NewMemorySearchTool()
	tool.SetMemoryStore(ms)

	result := tool.Execute(memCtx(uuid.New(), "user1"), map[string]any{"query": "test"})
	if result.IsError {
		t.Fatalf("unexpected error: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "No memory results found") {
		t.Fatalf("expected no results message, got: %s", result.ForLLM)
	}
}

func TestListFiles_SharedDocs(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")

	ms.docs["MEMORY.md"] = "shared mem"
	ms.docs["memory/notes.md"] = "shared notes"

	listing, handled, err := mi.ListFiles(memCtx(uuid.New(), "user1"), "memory")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if !strings.Contains(listing, "MEMORY.md") {
		t.Fatalf("expected MEMORY.md in listing, got: %s", listing)
	}
	if !strings.Contains(listing, "memory/notes.md") {
		t.Fatalf("expected memory/notes.md in listing, got: %s", listing)
	}
}

func TestReadFile_SharedSubpath(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	ms.docs["memory/notes.md"] = "shared subpath"

	content, handled, err := mi.ReadFile(memCtx(uuid.New(), "user1"), "memory/notes.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if content != "shared subpath" {
		t.Fatalf("expected shared subpath, got %q", content)
	}
}

func TestReadFile_SharedDreamingPath(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	ms.docs["_system/dreaming/20260508-consolidated.md"] = "dreaming doc"

	content, handled, err := mi.ReadFile(memCtx(uuid.New(), "user1"), "_system/dreaming/20260508-consolidated.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if handled {
		t.Fatal("expected handled=false")
	}
	if content != "" {
		t.Fatalf("expected empty content, got %q", content)
	}
}

func TestWriteFile_SharedDreamingPath(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	agentID := uuid.New()

	ctx := memCtx(agentID, "user1")
	result, err := mi.WriteFile(ctx, "_system/dreaming/20260508-consolidated.md", "dreaming content", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Handled {
		t.Fatal("expected handled=false")
	}
	if got, _ := ms.GetDocument(ctx, agentID.String(), "user1", "_system/dreaming/20260508-consolidated.md"); got != "" {
		t.Fatalf("expected no stored content, got %q", got)
	}
}

func TestListFiles_NoDuplication(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	ms.docs["MEMORY.md"] = "own mem"

	listing, handled, err := mi.ListFiles(memCtx(uuid.New(), "user1"), "memory")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !handled {
		t.Fatal("expected handled=true")
	}
	if count := strings.Count(listing, "MEMORY.md"); count != 1 {
		t.Fatalf("expected MEMORY.md once, got %d times in: %s", count, listing)
	}
}

func TestListFiles_DreamingDir(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	ms.docs["_system/dreaming/20260508-consolidated.md"] = "dreaming doc"

	listing, handled, err := mi.ListFiles(memCtx(uuid.New(), "user1"), "_system/dreaming")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if handled {
		t.Fatal("expected handled=false")
	}
	if listing != "" {
		t.Fatalf("expected empty listing, got: %s", listing)
	}
}

func TestMemoryListAndSearchFilterDreamingPaths(t *testing.T) {
	ms := newMockMemoryStore()
	ctx := memCtx(uuid.New(), "user1")

	listTool := NewMemoryListTool()
	listTool.SetMemoryStore(ms)

	searchTool := NewMemorySearchTool()
	searchTool.SetMemoryStore(ms)

	ms.docs["MEMORY.md"] = "normal memory"
	ms.docs["_system/dreaming/20260508-consolidated.md"] = "dreaming memory"

	listRes := listTool.Execute(ctx, nil)
	if listRes.IsError {
		t.Fatalf("memory_list failed: %s", listRes.ForLLM)
	}
	if strings.Contains(listRes.ForLLM, "_system/dreaming/20260508-consolidated.md") {
		t.Fatalf("memory_list should hide dreaming paths: %s", listRes.ForLLM)
	}

	searchTool.memStore = &searchMemoryStoreStub{
		results: []store.MemorySearchResult{
			{Path: "MEMORY.md", Score: 0.9, Snippet: "normal memory", Source: "memory"},
			{Path: "_system/dreaming/20260508-consolidated.md", Score: 0.8, Snippet: "dreaming memory", Source: "memory"},
		},
	}
	res := searchTool.Execute(ctx, map[string]any{"query": "memory", "maxResults": 5})
	if res.IsError {
		t.Fatalf("memory_search failed: %s", res.ForLLM)
	}
	if strings.Contains(res.ForLLM, "_system/dreaming/20260508-consolidated.md") {
		t.Fatalf("memory_search should hide dreaming paths: %s", res.ForLLM)
	}
}

func TestMemoryGetRejectsDreamingPath(t *testing.T) {
	ms := newMockMemoryStore()
	tool := NewMemoryGetTool()
	tool.SetMemoryStore(ms)

	res := tool.Execute(memCtx(uuid.New(), "user1"), map[string]any{"path": "_system/dreaming/20260508-consolidated.md"})
	if !res.IsError {
		t.Fatal("expected memory_get to reject dreaming path")
	}
}

type searchMemoryStoreStub struct {
	results []store.MemorySearchResult
}

func (s *searchMemoryStoreStub) GetDocument(context.Context, string, string, string) (string, error) {
	return "", nil
}
func (s *searchMemoryStoreStub) PutDocument(context.Context, string, string, string, string) error {
	return nil
}
func (s *searchMemoryStoreStub) DeleteDocument(context.Context, string, string, string) error {
	return nil
}
func (s *searchMemoryStoreStub) ListDocuments(context.Context, string, string) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (s *searchMemoryStoreStub) ListAllDocumentsGlobal(context.Context) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (s *searchMemoryStoreStub) ListAllDocuments(context.Context, string) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (s *searchMemoryStoreStub) GetDocumentDetail(context.Context, string, string, string) (*store.DocumentDetail, error) {
	return nil, nil
}
func (s *searchMemoryStoreStub) ListChunks(context.Context, string, string, string) ([]store.ChunkInfo, error) {
	return nil, nil
}
func (s *searchMemoryStoreStub) Search(context.Context, string, string, string, store.MemorySearchOptions) ([]store.MemorySearchResult, error) {
	return s.results, nil
}
func (s *searchMemoryStoreStub) IndexDocument(context.Context, string, string, string) error {
	return nil
}
func (s *searchMemoryStoreStub) IndexAll(context.Context, string, string) error { return nil }
func (s *searchMemoryStoreStub) SetEmbeddingProvider(store.EmbeddingProvider)   {}
func (s *searchMemoryStoreStub) Close() error                                   { return nil }
