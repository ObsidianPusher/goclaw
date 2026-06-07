package tools

import (
	"strings"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/runstatus"
)

func TestSummarizeDelegationResult(t *testing.T) {
	dr := DelegateResult{
		Content: strings.Repeat("delegated work ", 200),
		Media:   []bus.MediaFile{{Path: "/tmp/a.png"}},
		Status:  runstatus.Completed,
	}

	summary := summarizeDelegationResult(dr)
	if !strings.Contains(summary, "status=completed") {
		t.Fatalf("missing status in %q", summary)
	}
	if !strings.Contains(summary, "media=1 file(s)") {
		t.Fatalf("missing media count in %q", summary)
	}
	if len([]rune(summary)) > 1400 {
		t.Fatalf("summary too large: %d", len([]rune(summary)))
	}
}
