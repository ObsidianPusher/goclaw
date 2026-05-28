package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecute_BlocksFilePathsOutsideAccessRoot(t *testing.T) {
	workspace := t.TempDir()
	tool := NewExecTool(workspace, false)
	ctx := WithToolWorkspace(context.Background(), workspace)

	result := tool.Execute(ctx, map[string]any{
		"command": "ls /usr/bin",
	})
	if !result.IsError {
		t.Fatalf("expected /usr/bin to be blocked, got success: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "file access root") {
		t.Fatalf("expected file-access-root error, got: %s", result.ForLLM)
	}
}

func TestExecute_AllowsFilePathsInsideAccessRoot(t *testing.T) {
	workspace := t.TempDir()
	target := filepath.Join(workspace, "hello.txt")
	if err := os.WriteFile(target, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	tool := NewExecTool(workspace, false)
	ctx := WithToolWorkspace(context.Background(), workspace)

	result := tool.Execute(ctx, map[string]any{
		"command": "ls " + workspace,
	})
	if result.IsError {
		t.Fatalf("expected workspace path to be allowed, got: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "hello.txt") {
		t.Fatalf("expected ls output to include hello.txt, got: %s", result.ForLLM)
	}
}

func TestExecute_AllowsDevNullRedirection(t *testing.T) {
	workspace := t.TempDir()
	tool := NewExecTool(workspace, false)
	ctx := WithToolWorkspace(context.Background(), workspace)

	result := tool.Execute(ctx, map[string]any{
		"command": "printf hello >/dev/null",
	})
	if result.IsError {
		t.Fatalf("expected /dev/null redirection to be allowed, got: %s", result.ForLLM)
	}
}

func TestExecute_StillBlocksOtherDevPaths(t *testing.T) {
	workspace := t.TempDir()
	tool := NewExecTool(workspace, false)
	ctx := WithToolWorkspace(context.Background(), workspace)

	result := tool.Execute(ctx, map[string]any{
		"command": "cat /dev/zero",
	})
	if !result.IsError {
		t.Fatal("expected /dev/zero to be blocked")
	}
	if !strings.Contains(result.ForLLM, "file access root") {
		t.Fatalf("expected file-access-root error, got: %s", result.ForLLM)
	}
}
