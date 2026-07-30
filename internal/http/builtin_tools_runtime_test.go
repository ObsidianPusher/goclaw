package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
)

type builtinToolStoreStub struct {
	list []store.BuiltinToolDef
	byID map[string]store.BuiltinToolDef
}

func (s *builtinToolStoreStub) List(context.Context) ([]store.BuiltinToolDef, error) {
	return append([]store.BuiltinToolDef(nil), s.list...), nil
}
func (s *builtinToolStoreStub) Get(_ context.Context, name string) (*store.BuiltinToolDef, error) {
	if def, ok := s.byID[name]; ok {
		cp := def
		return &cp, nil
	}
	return nil, errors.New("not found")
}
func (s *builtinToolStoreStub) Update(context.Context, string, map[string]any) error { return nil }
func (s *builtinToolStoreStub) Seed(context.Context, []store.BuiltinToolDef) error   { return nil }
func (s *builtinToolStoreStub) ListEnabled(context.Context) ([]store.BuiltinToolDef, error) {
	return nil, nil
}
func (s *builtinToolStoreStub) GetSettings(context.Context, string) (json.RawMessage, error) {
	return nil, nil
}

type builtinRuntimeMeta struct {
	Runtime struct {
		Available bool `json:"available"`
		Callable  bool `json:"callable"`
	} `json:"runtime"`
}

func TestBuiltinToolsHandler_ListEnrichesRuntimeAvailability(t *testing.T) {
	reg := tools.NewRegistry()
	reg.Register(&builtinRuntimeMockTool{name: "exec"})
	reg.Register(&builtinRuntimeMockTool{name: "browser"})
	reg.Disable("browser")

	storeStub := &builtinToolStoreStub{
		list: []store.BuiltinToolDef{
			{Name: "exec", Metadata: json.RawMessage(`{"runtime":{"available":true,"callable":true}}`), CreatedAt: time.Now(), UpdatedAt: time.Now()},
			{Name: "browser", Metadata: json.RawMessage(`{"runtime":{"available":true,"callable":true}}`), CreatedAt: time.Now(), UpdatedAt: time.Now()},
			{Name: "cron", Metadata: json.RawMessage(`{"runtime":{"available":true,"callable":true}}`), CreatedAt: time.Now(), UpdatedAt: time.Now()},
		},
	}
	h := &BuiltinToolsHandler{store: storeStub, runtimeTools: reg}

	req := httptest.NewRequest("GET", "/v1/tools/builtin", nil)
	rec := httptest.NewRecorder()
	h.handleList(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Tools []struct {
			Name     string          `json:"name"`
			Metadata json.RawMessage `json:"metadata"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	got := make(map[string]builtinRuntimeMeta, len(body.Tools))
	for _, toolDef := range body.Tools {
		var meta builtinRuntimeMeta
		if err := json.Unmarshal(toolDef.Metadata, &meta); err != nil {
			t.Fatalf("unmarshal metadata for %s: %v", toolDef.Name, err)
		}
		got[toolDef.Name] = meta
	}

	if !got["exec"].Runtime.Available || !got["exec"].Runtime.Callable {
		t.Fatalf("exec runtime = %+v, want available+callable", got["exec"].Runtime)
	}
	if !got["browser"].Runtime.Available || got["browser"].Runtime.Callable {
		t.Fatalf("browser runtime = %+v, want available=true callable=false", got["browser"].Runtime)
	}
	if got["cron"].Runtime.Available || got["cron"].Runtime.Callable {
		t.Fatalf("cron runtime = %+v, want available=false callable=false", got["cron"].Runtime)
	}
}

type builtinRuntimeMockTool struct {
	name string
}

func (m *builtinRuntimeMockTool) Name() string               { return m.name }
func (m *builtinRuntimeMockTool) Description() string        { return "mock" }
func (m *builtinRuntimeMockTool) Parameters() map[string]any { return map[string]any{"type": "object"} }
func (m *builtinRuntimeMockTool) Execute(context.Context, map[string]any) *tools.Result {
	return tools.NewResult("ok")
}
