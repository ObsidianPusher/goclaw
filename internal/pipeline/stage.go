// Package pipeline provides a pluggable stage-based agent execution pipeline.
// All agent runs use this pipeline (v3 architecture).
//
// 8-stage loop: context → history → prompt → think → act → observe → memory → summarize.
package pipeline

import "context"

// StageResult signals how the pipeline should proceed after a stage.
type StageResult int

const (
	Continue  StageResult = iota // proceed to next stage
	BreakLoop                    // exit iteration loop (normal completion)
	AbortRun                     // abort entire run (error/kill)
)

// Stage is a single step in the agent pipeline.
// Stages are stateless — all mutable state lives in RunState.
type Stage interface {
	// Name returns a human-readable identifier for logging/tracing.
	Name() string

	// Execute performs the stage's work and returns an explicit control signal.
	// Continue means proceed to the next stage.
	// BreakLoop means finish the current iteration loop successfully.
	// AbortRun means terminate the run early.
	Execute(ctx context.Context, state *RunState) (StageResult, error)
}
