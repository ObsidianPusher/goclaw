package memory

import (
	"strings"
	"testing"
)

func TestClipTextToApproxTokens_ClipsLongContent(t *testing.T) {
	text := strings.Repeat("abcdef ", 40)
	clipped := clipTextToApproxTokens(text, 12)
	if clipped == "" {
		t.Fatal("expected clipped text")
	}
	if approxTokenCount(clipped) > 12 {
		t.Fatalf("clipped token count = %d, want <= 12", approxTokenCount(clipped))
	}
	if !strings.HasSuffix(clipped, "...") {
		t.Fatalf("expected ellipsis suffix, got %q", clipped)
	}
}

func TestClipTextToApproxTokens_UnicodeSafe(t *testing.T) {
	text := strings.Repeat("项目进展很好", 20)
	clipped := clipTextToApproxTokens(text, 10)
	if clipped == "" {
		t.Fatal("expected clipped unicode text")
	}
	if approxTokenCount(clipped) > 10 {
		t.Fatalf("clipped token count = %d, want <= 10", approxTokenCount(clipped))
	}
	for _, r := range clipped {
		if r == '\uFFFD' {
			t.Fatalf("invalid utf-8 boundary in %q", clipped)
		}
	}
}
