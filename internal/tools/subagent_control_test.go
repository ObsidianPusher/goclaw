package tools

import (
	"context"
	"testing"
	"time"
)

func TestWaitWithContextHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	if err := waitWithContext(ctx, 500*time.Millisecond); err == nil {
		t.Fatal("expected cancellation error, got nil")
	}
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("waitWithContext returned too slowly after cancellation: %s", elapsed)
	}
}

func TestScheduleArchiveHonorsCancellation(t *testing.T) {
	sm := &SubagentManager{
		tasks: make(map[string]*SubagentTask),
	}
	sm.tasks["task-1"] = &SubagentTask{ID: "task-1", Status: TaskStatusCompleted}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	sm.scheduleArchive(ctx, "task-1", time.Hour)
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("scheduleArchive returned too slowly after cancellation: %s", elapsed)
	}
	if _, ok := sm.tasks["task-1"]; !ok {
		t.Fatal("expected cancelled archive wait to leave task untouched")
	}
}
