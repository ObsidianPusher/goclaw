package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func parseMutationPayload(t *testing.T, result *Result) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(result.ForLLM), &payload); err != nil {
		t.Fatalf("failed to parse mutation payload %q: %v", result.ForLLM, err)
	}
	return payload
}

func TestWriteFilePreviewDoesNotApply(t *testing.T) {
	workspace := t.TempDir()
	tool := NewWriteFileTool(workspace, true)
	path := filepath.Join(workspace, "preview.txt")
	if err := os.WriteFile(path, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := tool.Execute(context.Background(), map[string]any{
		"path":    "preview.txt",
		"content": "after",
		"preview": true,
	})
	if result.IsError {
		t.Fatalf("expected preview success, got error: %s", result.ForLLM)
	}

	payload := parseMutationPayload(t, result)
	if payload["status"] != mutationStatusPreviewReady {
		t.Fatalf("status = %v, want %s", payload["status"], mutationStatusPreviewReady)
	}
	if payload["change_id"] == "" {
		t.Fatal("expected preview to return change_id")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "before" {
		t.Fatalf("preview should not apply change, got %q", string(got))
	}
}

func TestWriteFileConfirmAndRollback(t *testing.T) {
	workspace := t.TempDir()
	writeTool := NewWriteFileTool(workspace, true)
	rollbackTool := NewRollbackChangeTool(workspace, true)
	path := filepath.Join(workspace, "confirm.txt")
	if err := os.WriteFile(path, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}

	preview := writeTool.Execute(context.Background(), map[string]any{
		"path":            "confirm.txt",
		"content":         "after",
		"require_confirm": true,
		"deliver":         false,
	})
	if preview.IsError {
		t.Fatalf("preview failed: %s", preview.ForLLM)
	}
	changeID, _ := parseMutationPayload(t, preview)["change_id"].(string)
	if changeID == "" {
		t.Fatal("expected change_id")
	}

	applied := writeTool.Execute(context.Background(), map[string]any{
		"confirm_change_id": changeID,
	})
	if applied.IsError {
		t.Fatalf("confirm failed: %s", applied.ForLLM)
	}
	if got, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	} else if string(got) != "after" {
		t.Fatalf("confirmed file = %q, want after", string(got))
	}

	rolledBack := rollbackTool.Execute(context.Background(), map[string]any{
		"change_id": changeID,
	})
	if rolledBack.IsError {
		t.Fatalf("rollback failed: %s", rolledBack.ForLLM)
	}
	if got, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	} else if string(got) != "before" {
		t.Fatalf("rolled back file = %q, want before", string(got))
	}
}

func TestWriteFileConfirmDetectsConflict(t *testing.T) {
	workspace := t.TempDir()
	tool := NewWriteFileTool(workspace, true)
	path := filepath.Join(workspace, "conflict.txt")
	if err := os.WriteFile(path, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}

	preview := tool.Execute(context.Background(), map[string]any{
		"path":            "conflict.txt",
		"content":         "after",
		"require_confirm": true,
		"deliver":         false,
	})
	if preview.IsError {
		t.Fatalf("preview failed: %s", preview.ForLLM)
	}
	changeID, _ := parseMutationPayload(t, preview)["change_id"].(string)

	if err := os.WriteFile(path, []byte("outside change"), 0o644); err != nil {
		t.Fatal(err)
	}

	confirm := tool.Execute(context.Background(), map[string]any{
		"confirm_change_id": changeID,
	})
	if !confirm.IsError {
		t.Fatal("expected conflict error after external modification")
	}
	if confirm.ErrorCode != "change_conflict" {
		t.Fatalf("error_code = %q, want change_conflict", confirm.ErrorCode)
	}
}

func TestEditConfirmAndRollback(t *testing.T) {
	workspace := t.TempDir()
	editTool := NewEditTool(workspace, true)
	rollbackTool := NewRollbackChangeTool(workspace, true)
	path := filepath.Join(workspace, "edit.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}

	preview := editTool.Execute(context.Background(), map[string]any{
		"path":            "edit.txt",
		"old_string":      "world",
		"new_string":      "team",
		"require_confirm": true,
	})
	if preview.IsError {
		t.Fatalf("edit preview failed: %s", preview.ForLLM)
	}
	changeID, _ := parseMutationPayload(t, preview)["change_id"].(string)

	applied := editTool.Execute(context.Background(), map[string]any{
		"confirm_change_id": changeID,
	})
	if applied.IsError {
		t.Fatalf("edit confirm failed: %s", applied.ForLLM)
	}
	if got, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	} else if string(got) != "hello team" {
		t.Fatalf("edited file = %q, want %q", string(got), "hello team")
	}

	rolledBack := rollbackTool.Execute(context.Background(), map[string]any{
		"change_id": changeID,
	})
	if rolledBack.IsError {
		t.Fatalf("edit rollback failed: %s", rolledBack.ForLLM)
	}
	if got, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	} else if string(got) != "hello world" {
		t.Fatalf("rolled back file = %q, want %q", string(got), "hello world")
	}
}
