package cmd

import (
	"encoding/json"
	"testing"
)

func TestBuiltinToolSeedDataIncludesRuntimeEnvs(t *testing.T) {
	tools := builtinToolSeedData()
	got := map[string]bool{}
	for _, tool := range tools {
		got[tool.Name] = true
	}

	for _, name := range []string{"python3", "github-bin"} {
		if !got[name] {
			t.Fatalf("expected builtin tool seed to include %q", name)
		}
	}
}

func TestBuiltinToolSeedDataIncludesUnifiedMetadata(t *testing.T) {
	tools := builtinToolSeedData()
	for _, tool := range tools {
		if tool.Name != "skill_search" {
			continue
		}

		var meta struct {
			Aliases []string `json:"aliases"`
			Runtime struct {
				ExecutionMode string `json:"execution_mode"`
				Scope         string `json:"scope"`
			} `json:"runtime"`
		}
		if err := json.Unmarshal(tool.Metadata, &meta); err != nil {
			t.Fatalf("unmarshal metadata: %v", err)
		}
		if meta.Runtime.ExecutionMode != "discovery-only" {
			t.Fatalf("expected discovery-only execution mode, got %q", meta.Runtime.ExecutionMode)
		}
		if meta.Runtime.Scope != "discovery" {
			t.Fatalf("expected discovery scope, got %q", meta.Runtime.Scope)
		}
		if len(meta.Aliases) != 0 {
			t.Fatalf("expected no aliases for skill_search, got %v", meta.Aliases)
		}
		return
	}

	t.Fatal("skill_search seed not found")
}
