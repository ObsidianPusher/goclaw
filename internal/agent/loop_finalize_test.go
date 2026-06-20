package agent

import (
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/runstatus"
)

func TestLegacyRunStatus_EmptyContentBlocked(t *testing.T) {
	t.Parallel()
	rs := &runState{}

	if got := legacyRunStatus(rs); got != runstatus.Blocked {
		t.Fatalf("legacyRunStatus() = %v, want blocked", got)
	}
}

func TestLegacyRunStatus_EmptyContentWithMediaCompleted(t *testing.T) {
	t.Parallel()
	rs := &runState{
		mediaResults: []MediaResult{{Path: "/tmp/out.png", ContentType: "image/png"}},
	}

	if got := legacyRunStatus(rs); got != runstatus.Completed {
		t.Fatalf("legacyRunStatus() = %v, want completed when media is present", got)
	}
}
