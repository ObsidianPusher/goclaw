package tools

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestToolAliasListSorted(t *testing.T) {
	aliases := ToolAliasList("exec")
	want := []string{"Bash", "bash"}
	if !slices.Equal(aliases, want) {
		t.Fatalf("aliases = %v, want %v", aliases, want)
	}
}

func TestCanonicalToolNameResolvesAlias(t *testing.T) {
	if got := CanonicalToolName("WebSearch"); got != "web_search" {
		t.Fatalf("CanonicalToolName(WebSearch) = %q", got)
	}
}

func TestToolDescriptorMetadataJSONIncludesRuntimeSemantics(t *testing.T) {
	desc, ok := ToolDescriptorByName("skill_search")
	if !ok {
		t.Fatal("skill_search descriptor missing")
	}

	var meta struct {
		Aliases      []string `json:"aliases"`
		Capabilities []string `json:"capabilities"`
		Runtime      struct {
			Available     bool   `json:"available"`
			Callable      bool   `json:"callable"`
			Scope         string `json:"scope"`
			ExecutionMode string `json:"execution_mode"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(desc.MetadataJSON(), &meta); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}

	if !meta.Runtime.Available || !meta.Runtime.Callable {
		t.Fatalf("unexpected runtime flags: %+v", meta.Runtime)
	}
	if meta.Runtime.Scope != "discovery" {
		t.Fatalf("scope = %q, want discovery", meta.Runtime.Scope)
	}
	if meta.Runtime.ExecutionMode != "discovery-only" {
		t.Fatalf("execution_mode = %q, want discovery-only", meta.Runtime.ExecutionMode)
	}
	if len(meta.Aliases) != 0 {
		t.Fatalf("aliases = %v, want none", meta.Aliases)
	}
	if !slices.Contains(meta.Capabilities, "read-only") {
		t.Fatalf("capabilities = %v, want read-only", meta.Capabilities)
	}
}
