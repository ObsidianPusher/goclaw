package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
)

func TestConnectServerWebDAVRegistersFixedToolSet(t *testing.T) {
	reg := tools.NewRegistry()
	m := NewManager(reg)
	settings := json.RawMessage(`{
		"webdav": {
			"ip": "127.0.0.1",
			"port": 80,
			"dav_suffix": "/dav",
			"username": "user",
			"password": "pass"
		}
	}`)

	if err := m.connectServer(context.Background(), "docs", "webdav", "", nil, nil, "", nil, settings, "", 60, uuid.Nil); err != nil {
		t.Fatalf("connectServer(webdav) failed: %v", err)
	}

	got := m.ServerToolNames("docs")
	want := []string{
		"mcp_docs__list_files",
		"mcp_docs__read_file",
		"mcp_docs__write_file",
		"mcp_docs__edit",
		"mcp_docs__delete_file",
		"mcp_docs__mkdir",
	}
	if len(got) != len(want) {
		t.Fatalf("tool count = %d, want %d (%v)", len(got), len(want), got)
	}
	for i, name := range want {
		if got[i] != name {
			t.Fatalf("tool[%d] = %q, want %q", i, got[i], name)
		}
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("tool %q not registered", name)
		}
	}
}

func TestDiscoverWebDAVTools_ReturnsFixedToolSet(t *testing.T) {
	settings := json.RawMessage(`{
		"webdav": {
			"ip": "127.0.0.1",
			"port": 80,
			"dav_suffix": "/dav",
			"username": "user",
			"password": "pass"
		}
	}`)
	infos, err := DiscoverWebDAVTools("docs", "", settings)
	if err != nil {
		t.Fatalf("DiscoverWebDAVTools failed: %v", err)
	}
	if len(infos) != 6 {
		t.Fatalf("tool count = %d, want 6", len(infos))
	}
}
