package agent

import (
	"context"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/pipeline"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
)

func TestMakeBuildFilteredTools_CachesWithinIteration(t *testing.T) {
	reg := tools.NewRegistry()
	reg.Register(&mockTool{name: "tool_a"})

	l := &Loop{
		maxIterations: 10,
		tools:         reg,
		registry:      reg,
	}
	req := &RunRequest{}
	cb := l.makeBuildFilteredTools(req)

	state := &pipeline.RunState{
		Ctx:       context.Background(),
		Input:     &pipeline.RunInput{},
		Messages:  pipeline.NewMessageBuffer(providers.Message{}),
		Iteration: 1,
	}

	first, err := cb(state)
	if err != nil {
		t.Fatalf("first call error: %v", err)
	}
	if len(first) != 1 || first[0].Function.Name != "tool_a" {
		t.Fatalf("unexpected first defs: %#v", first)
	}

	reg.Register(&mockTool{name: "tool_b"})

	second, err := cb(state)
	if err != nil {
		t.Fatalf("second call error: %v", err)
	}
	if len(second) != 1 || second[0].Function.Name != "tool_a" {
		t.Fatalf("expected same-iteration cache hit, got %#v", second)
	}

	state.Iteration = 2
	third, err := cb(state)
	if err != nil {
		t.Fatalf("third call error: %v", err)
	}
	if len(third) != 2 {
		t.Fatalf("expected next iteration to rebuild defs, got %#v", third)
	}
}
