package agent

import (
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

func TestBuildPipelineDeps_ResolveContextWindow_UsesStricterConfiguredLimit(t *testing.T) {
	registry := providers.NewInMemoryRegistry()

	loop := &Loop{
		contextWindow: 20_000,
		modelRegistry: registry,
	}

	deps := loop.buildPipelineDeps(&RunRequest{}, &runState{})
	got := deps.ResolveContextWindow("anthropic", "claude-sonnet-4-6")
	if got != 20_000 {
		t.Fatalf("ResolveContextWindow = %d, want 20000", got)
	}
}

func TestBuildPipelineDeps_ResolveContextWindow_FallsBackToModelWhenConfigUnset(t *testing.T) {
	registry := providers.NewInMemoryRegistry()

	loop := &Loop{
		contextWindow: 0,
		modelRegistry: registry,
	}

	deps := loop.buildPipelineDeps(&RunRequest{}, &runState{})
	got := deps.ResolveContextWindow("anthropic", "claude-sonnet-4-6")
	if got != 200_000 {
		t.Fatalf("ResolveContextWindow = %d, want 200000", got)
	}
}
