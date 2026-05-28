package tools

import (
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestApplyEditMemoryFriendly_ExactMatch(t *testing.T) {
	got, result := applyEditMemoryFriendly("a\nb\nc\n", "b", "x", false)
	if result != nil {
		t.Fatalf("unexpected error: %v", result)
	}
	if got != "a\nx\nc\n" {
		t.Fatalf("got %q, want %q", got, "a\nx\nc\n")
	}
}

func TestApplyEditMemoryFriendly_NewlineFallback(t *testing.T) {
	content := "## 服务器地址\r\n- **URL**: https://[SERVER_IP]:21476\r\n\r\n## 认证信息\r\n"
	oldStr := "- **URL**: https://[SERVER_IP]:21476\n"
	newStr := "- **URL**: https://192.168.5.50:21476\n"

	got, result := applyEditMemoryFriendly(content, oldStr, newStr, false)
	if result != nil {
		t.Fatalf("unexpected error: %v", result)
	}
	want := "## 服务器地址\r\n- **URL**: https://192.168.5.50:21476\r\n\r\n## 认证信息\r\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestApplyEditMemoryFriendly_MarkdownFallback(t *testing.T) {
	content := "# Alist\n- **服务器**: https://[SERVER_IP]:21476\n"
	oldStr := "服务器: https://[SERVER_IP]:21476"
	newStr := "服务器: https://192.168.5.50:21476"

	got, result := applyEditMemoryFriendly(content, oldStr, newStr, false)
	if result != nil {
		t.Fatalf("unexpected error: %v", result)
	}
	want := "# Alist\n- 服务器: https://192.168.5.50:21476\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEditTool_MemoryDreamingPath(t *testing.T) {
	ms := newMockMemoryStore()
	mi := NewMemoryInterceptor(ms, "/workspace")
	tool := NewEditTool("/workspace", false)
	tool.SetMemoryInterceptor(mi)

	agentID := uuid.New()
	ctx := memCtx(agentID, "user1")
	ctx = store.WithAgentID(ctx, agentID)

	ms.docs["_system/dreaming/20260508-consolidated.md"] = "line one\nline two\n"

	result := tool.Execute(ctx, map[string]any{
		"path":        "_system/dreaming/20260508-consolidated.md",
		"old_string":  "line two",
		"new_string":  "line two updated",
		"replace_all": false,
	})
	if !result.IsError {
		t.Fatal("expected dreaming path edit to be rejected")
	}
	if got := ms.docs["_system/dreaming/20260508-consolidated.md"]; got != "line one\nline two\n" {
		t.Fatalf("dreaming content should remain unchanged, got %q", got)
	}
}

func TestApplyEditMemoryFriendly_IdempotentRetry(t *testing.T) {
	content := "| 服务器地址 | http://192.168.5.50:80 |\n"
	oldStr := "| 服务器地址 | https://[SERVER_IP]:21476 |"
	newStr := "| 服务器地址 | http://192.168.5.50:80 |"

	got, result := applyEditMemoryFriendly(content, oldStr, newStr, false)
	if result != nil {
		t.Fatalf("expected idempotent retry to succeed, got error: %v", result)
	}
	if got != content {
		t.Fatalf("got %q, want %q", got, content)
	}
}
