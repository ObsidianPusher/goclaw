package cmd

import "testing"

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
