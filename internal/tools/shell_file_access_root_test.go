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

func TestValidateExecPathScope_PythonScriptAndRemoteArg(t *testing.T) {
	workspace := t.TempDir()
	script := filepath.Join(workspace, "scripts", "run.py")
	if err := os.MkdirAll(filepath.Dir(script), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("print('ok')"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateExecPathScope("python3 "+script+" /dav/a", workspace); err != nil {
		t.Fatalf("expected python script path to validate and remote arg to be ignored, got: %v", err)
	}
}

func TestValidateExecPathScope_PythonModuleModeSkipsPathValidation(t *testing.T) {
	workspace := t.TempDir()
	if err := validateExecPathScope("python3 -m http.server /dav/a", workspace); err != nil {
		t.Fatalf("expected python -m to skip local path validation for args, got: %v", err)
	}
}

func TestValidateExecPathScope_CurlRemotePathAllowed(t *testing.T) {
	workspace := t.TempDir()
	if err := validateExecPathScope("curl /dav/a", workspace); err != nil {
		t.Fatalf("expected remote url path to bypass local path validation, got: %v", err)
	}
}

func TestValidateExecPathScope_CurlUploadStillValidatesLocalPath(t *testing.T) {
	workspace := t.TempDir()
	if err := validateExecPathScope("curl -T /usr/bin/python3 https://example.com/upload", workspace); err == nil {
		t.Fatal("expected curl upload local path outside root to be blocked")
	}
}
