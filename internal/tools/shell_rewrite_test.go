package tools

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteExecInterpreterWorkspaceScriptPath_PythonScript(t *testing.T) {
	workspace := t.TempDir()
	script := filepath.Join(workspace, "scripts", "run.py")
	got := rewriteExecInterpreterWorkspaceScriptPath("python3 "+script+" --flag", workspace, "")
	if strings.Contains(got, workspace) {
		t.Fatalf("expected workspace absolute path to be rewritten, got %q", got)
	}
	if !strings.Contains(got, "python3 scripts/run.py --flag") {
		t.Fatalf("unexpected rewritten command: %q", got)
	}
}

func TestRewriteExecInterpreterWorkspaceScriptPath_TeamWorkspace(t *testing.T) {
	workspace := t.TempDir()
	teamWorkspace := t.TempDir()
	target := filepath.Join(teamWorkspace, "shared", "report.py")
	got := rewriteExecInterpreterWorkspaceScriptPath("python3 "+target, workspace, teamWorkspace)
	if got != "python3 shared/report.py" {
		t.Fatalf("unexpected rewritten command: %q", got)
	}
}

func TestRewriteExecInterpreterWorkspaceScriptPath_LeavesExternalPathUntouched(t *testing.T) {
	workspace := t.TempDir()
	got := rewriteExecInterpreterWorkspaceScriptPath("python3 /usr/bin/tool.py", workspace, "")
	if got != "python3 /usr/bin/tool.py" {
		t.Fatalf("external path should remain absolute, got %q", got)
	}
}

func TestRewriteExecInterpreterWorkspaceScriptPath_DoesNotRewriteGenericCommands(t *testing.T) {
	workspace := t.TempDir()
	target := filepath.Join(workspace, "shared", "report.md")
	got := rewriteExecInterpreterWorkspaceScriptPath("cat "+target, workspace, "")
	if got != "cat "+target {
		t.Fatalf("generic command should be left untouched, got %q", got)
	}
}
