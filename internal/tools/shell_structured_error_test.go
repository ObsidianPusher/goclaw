package tools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExec_WorkingDirectoryInvalidReturnsStructuredError(t *testing.T) {
	tool := NewExecTool(t.TempDir(), false)

	result := tool.Execute(context.Background(), map[string]any{
		"command":     "pwd",
		"working_dir": "/definitely/outside/workspace",
	})

	if !result.IsError {
		t.Fatal("expected error result")
	}
	if result.ErrorCode != execErrorWorkingDirInvalid {
		t.Fatalf("ErrorCode = %q, want %q", result.ErrorCode, execErrorWorkingDirInvalid)
	}
}

func TestExec_CommandNotFoundReturnsStructuredError(t *testing.T) {
	tool := NewExecTool(t.TempDir(), false)

	result := tool.Execute(context.Background(), map[string]any{
		"command": "definitely_missing_command_goclaw_test",
	})

	if !result.IsError {
		t.Fatal("expected error result")
	}
	if result.ErrorCode != execErrorCommandNotFound {
		t.Fatalf("ErrorCode = %q, want %q (output: %s)", result.ErrorCode, execErrorCommandNotFound, result.ForLLM)
	}
}

func TestExec_PermissionDeniedReturnsStructuredError(t *testing.T) {
	workspace := t.TempDir()
	scriptPath := filepath.Join(workspace, "blocked.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho blocked\n"), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}

	tool := NewExecTool(workspace, false)
	result := tool.Execute(context.Background(), map[string]any{
		"command":     "./blocked.sh",
		"working_dir": workspace,
	})

	if !result.IsError {
		t.Fatal("expected error result")
	}
	if result.ErrorCode != execErrorPermissionDenied {
		t.Fatalf("ErrorCode = %q, want %q (output: %s)", result.ErrorCode, execErrorPermissionDenied, result.ForLLM)
	}
}

func TestExec_NonZeroExitReturnsStructuredError(t *testing.T) {
	tool := NewExecTool(t.TempDir(), false)

	result := tool.Execute(context.Background(), map[string]any{
		"command": "exit 7",
	})

	if !result.IsError {
		t.Fatal("expected error result")
	}
	if result.ErrorCode != execErrorNonZeroExit {
		t.Fatalf("ErrorCode = %q, want %q (output: %s)", result.ErrorCode, execErrorNonZeroExit, result.ForLLM)
	}
	if got, ok := result.ErrorMeta["exit_code"]; !ok || got != 7 {
		t.Fatalf("expected exit_code=7, got %#v", result.ErrorMeta)
	}
}

func TestExec_TimeoutReturnsStructuredError(t *testing.T) {
	tool := NewExecTool(t.TempDir(), false)
	tool.timeout = 100 * time.Millisecond

	result := tool.Execute(context.Background(), map[string]any{
		"command": "sleep 1",
	})

	if !result.IsError {
		t.Fatal("expected error result")
	}
	if result.ErrorCode != execErrorTimeout {
		t.Fatalf("ErrorCode = %q, want %q (output: %s)", result.ErrorCode, execErrorTimeout, result.ForLLM)
	}
}
