package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type memorySearchSpyStore struct {
	queries []string
	opts    []store.MemorySearchOptions
}

func (s *memorySearchSpyStore) GetDocument(context.Context, string, string, string) (string, error) {
	return "", nil
}
func (s *memorySearchSpyStore) PutDocument(context.Context, string, string, string, string) error {
	return nil
}
func (s *memorySearchSpyStore) DeleteDocument(context.Context, string, string, string) error {
	return nil
}
func (s *memorySearchSpyStore) ListDocuments(context.Context, string, string) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (s *memorySearchSpyStore) ListAllDocumentsGlobal(context.Context) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (s *memorySearchSpyStore) ListAllDocuments(context.Context, string) ([]store.DocumentInfo, error) {
	return nil, nil
}
func (s *memorySearchSpyStore) GetDocumentDetail(context.Context, string, string, string) (*store.DocumentDetail, error) {
	return nil, nil
}
func (s *memorySearchSpyStore) ListChunks(context.Context, string, string, string) ([]store.ChunkInfo, error) {
	return nil, nil
}
func (s *memorySearchSpyStore) Search(_ context.Context, query string, _, _ string, opts store.MemorySearchOptions) ([]store.MemorySearchResult, error) {
	s.queries = append(s.queries, query)
	s.opts = append(s.opts, opts)
	if query == "english customer name" {
		return []store.MemorySearchResult{{
			Path:      "memory/contracts.md",
			StartLine: 3,
			EndLine:   5,
			Score:     0.92,
			Snippet:   "customer alias mapping",
			Source:    "memory",
			Scope:     "global",
		}}, nil
	}
	return nil, nil
}
func (s *memorySearchSpyStore) IndexDocument(context.Context, string, string, string) error {
	return nil
}
func (s *memorySearchSpyStore) IndexAll(context.Context, string, string) error { return nil }
func (s *memorySearchSpyStore) Close() error                                   { return nil }

func TestMemorySearch_UsesVariantsAndStructuredOutput(t *testing.T) {
	spy := &memorySearchSpyStore{}
	tool := NewMemorySearchTool()
	tool.SetMemoryStore(spy)

	res := tool.Execute(memCtx(uuid.New(), "user-1"), map[string]any{
		"query":          "中文客户名",
		"query_variants": []any{"english customer name"},
		"route":          "documents",
		"source":         "memory",
		"path_prefix":    "memory/",
		"maxResults":     float64(3),
	})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.ForLLM)
	}

	if len(spy.queries) != 2 || spy.queries[0] != "中文客户名" || spy.queries[1] != "english customer name" {
		t.Fatalf("unexpected query sequence: %#v", spy.queries)
	}
	if len(spy.opts) == 0 || spy.opts[0].Route != "documents" || spy.opts[0].Source != "memory" || spy.opts[0].PathPrefix != "memory/" {
		t.Fatalf("unexpected search opts: %#v", spy.opts)
	}

	var body struct {
		Status            string   `json:"status"`
		Route             string   `json:"route"`
		QueryVariantsUsed []string `json:"query_variants_used"`
		Count             int      `json:"count"`
	}
	if err := json.Unmarshal([]byte(res.ForLLM), &body); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("status = %q, want ok", body.Status)
	}
	if body.Route != "documents" {
		t.Fatalf("route = %q, want documents", body.Route)
	}
	if body.Count != 1 {
		t.Fatalf("count = %d, want 1", body.Count)
	}
	if len(body.QueryVariantsUsed) != 2 {
		t.Fatalf("query_variants_used = %#v, want 2 entries", body.QueryVariantsUsed)
	}
}

func TestMemorySearch_NoResultsStillReturnsStructuredMessage(t *testing.T) {
	spy := &memorySearchSpyStore{}
	tool := NewMemorySearchTool()
	tool.SetMemoryStore(spy)

	res := tool.Execute(memCtx(uuid.New(), "user-1"), map[string]any{
		"query": "missing",
	})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.ForLLM)
	}

	var body struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Count   int    `json:"count"`
	}
	if err := json.Unmarshal([]byte(res.ForLLM), &body); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if body.Status != "no_results" {
		t.Fatalf("status = %q, want no_results", body.Status)
	}
	if body.Count != 0 {
		t.Fatalf("count = %d, want 0", body.Count)
	}
	if body.Message == "" {
		t.Fatal("expected no-results message")
	}
}
