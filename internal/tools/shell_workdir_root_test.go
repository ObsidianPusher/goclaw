package tools

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExec_AllowWorkingDirOutsideWorkspaceButInsideRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell working-dir behavior is POSIX-focused in this test")
	}

	workspace := t.TempDir()
	sibling := filepath.Join(filepath.Dir(workspace), "sibling")
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}

	tool := NewExecTool(workspace, false)
	ctx := WithToolWorkspace(context.Background(), workspace)

	result := tool.Execute(ctx, map[string]any{
		"command":      "pwd",
		"working_dir": sibling,
	})
	if result.IsError {
		t.Fatalf("expected working_dir inside root to succeed, got: %s", result.ForLLM)
	}
	got := strings.TrimSpace(result.ForLLM)
	want := canonicalPath(sibling)
	if got != want {
		t.Fatalf("expected cwd %q, got %q", want, got)
	}
}
