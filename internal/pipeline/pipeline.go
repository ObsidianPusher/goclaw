package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/runstatus"
)

// Pipeline orchestrates stage execution for a single agent run.
type Pipeline struct {
	setup     []Stage // runs once before iteration loop
	iteration []Stage // runs per iteration
	finalize  []Stage // runs once after loop

	Deps PipelineDeps
}

// NewPipeline creates a pipeline from explicit stage lists.
func NewPipeline(setup, iteration, finalize []Stage, deps PipelineDeps) *Pipeline {
	return &Pipeline{
		setup:     setup,
		iteration: iteration,
		finalize:  finalize,
		Deps:      deps,
	}
}

// NewDefaultPipeline creates the standard 8-stage pipeline.
// Setup: [ContextStage]. Iteration: [ThinkStage, PruneStage, ToolStage, ObserveStage, CheckpointStage].
// Finalize: [FinalizeStage].
func NewDefaultPipeline(deps PipelineDeps) *Pipeline {
	d := &deps
	memFlush := NewMemoryFlushStage(d)

	setup := []Stage{
		NewContextStage(d),
	}
	iteration := []Stage{
		NewThinkStage(d),
		NewPruneStage(d, memFlush),
		NewToolStage(d),
		NewObserveStage(d),
		NewCheckpointStage(d),
	}
	finalize := []Stage{
		NewFinalizeStage(d),
	}
	return NewPipeline(setup, iteration, finalize, deps)
}

// Run executes the full pipeline for a single agent run.
func (p *Pipeline) Run(ctx context.Context, state *RunState) (*RunResult, error) {
	start := time.Now()

	// 1. Setup (once)
	for _, stage := range p.setup {
		if _, err := stage.Execute(ctx, state); err != nil {
			return nil, fmt.Errorf("setup %s: %w", stage.Name(), err)
		}
	}
	// Propagate enriched context from setup stages (ContextStage injects agent/user/workspace values).
	if state.Ctx != nil {
		ctx = state.Ctx
	}

	// 2. Iteration loop
	// BreakLoop: complete all remaining stages in this iteration (ObserveStage must
	// capture FinalContent), then exit the outer loop.
	// AbortRun: exit inner loop immediately (unrecoverable, e.g. over budget after compaction).
	for state.Iteration = 0; state.Iteration < p.Deps.Config.MaxIterations; state.Iteration++ {
		for _, stage := range p.iteration {
			result, err := stage.Execute(ctx, state)
			if err != nil {
				return nil, fmt.Errorf("iter %d %s: %w", state.Iteration, stage.Name(), err)
			}
			if result != Continue {
				state.ExitCode = result
			}
			// AbortRun exits inner loop immediately — skip remaining stages.
			if result == AbortRun {
				break
			}
		}

		if state.ExitCode == BreakLoop &&
			state.Observe.InjectedMessages > 0 &&
			state.Think.LastResponse != nil &&
			len(state.Think.LastResponse.ToolCalls) == 0 {
			// A user follow-up arrived while the model was wrapping up a final answer.
			// Continue with another iteration so the injected message is actually handled
			// instead of being flushed to history and left unanswered.
			state.ExitCode = Continue
			state.Observe.FinalContent = ""
			state.Observe.FinalThinking = ""
			continue
		}

		if state.ExitCode == AbortRun || state.ExitCode == BreakLoop {
			break
		}
		if ctx.Err() != nil {
			state.ExitCode = AbortRun
			state.Status = runstatus.FromContextErr(ctx.Err())
			break
		}
	}

	if state.Status == "" {
		state.Status = state.resolveStatus()
	}

	// 3. Finalize (once, errors logged not fatal).
	// Use background context so finalize stages can persist state even after cancellation.
	finalizeCtx := context.WithoutCancel(ctx)
	for _, stage := range p.finalize {
		if _, err := stage.Execute(finalizeCtx, state); err != nil {
			slog.Warn("finalize stage error", "stage", stage.Name(), "err", err)
		}
	}

	result := state.BuildResult()
	result.Duration = time.Since(start)
	return result, nil
}
