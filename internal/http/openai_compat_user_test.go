package http

import "testing"

func TestResolveOpenAIUserID(t *testing.T) {
	if got := resolveOpenAIUserID(""); got != "system" {
		t.Fatalf("empty user should fallback to system, got %q", got)
	}
	if got := resolveOpenAIUserID("alice"); got != "alice" {
		t.Fatalf("valid user should pass through, got %q", got)
	}
	if got := resolveOpenAIUserID(""); got != "system" {
		t.Fatalf("empty user should always fallback to system, got %q", got)
	}
}
