package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/store"
	"golang.org/x/text/unicode/norm"
)

const (
	execErrorPolicyBlocked      = "policy_blocked"
	execErrorWorkingDirInvalid  = "working_directory_invalid"
	execErrorPathScopeDenied    = "path_scope_denied"
	execErrorCommandStartFailed = "command_start_failed"
	execErrorCommandNotFound    = "command_not_found"
	execErrorPermissionDenied   = "permission_denied"
	execErrorTimeout            = "timeout"
	execErrorAborted            = "aborted"
	execErrorNonZeroExit        = "non_zero_exit"
	execErrorInvalidArguments   = "invalid_arguments"
)

// Dangerous command patterns organized into configurable deny groups.
// Defense-in-depth: patterns complement sandbox hardening (cap-drop ALL,
// no-new-privileges, pids-limit, memory limit).
// Sources: OWASP Agentic AI Top 10, Claude Code CVE-2025-66032, MITRE ATT&CK,
// PayloadsAllTheThings, Trail of Bits prompt-injection-to-RCE research.
// Groups and patterns defined in shell_deny_groups.go.

// DefaultDenyPatterns returns all patterns from groups where Default=true.
// Backward-compatible wrapper for code that doesn't use per-agent overrides.
func DefaultDenyPatterns() []*regexp.Regexp {
	return ResolveDenyPatterns(nil)
}

// ExecTool executes shell commands on the host with workspace and policy checks.
type ExecTool struct {
	workspace        string
	timeout          time.Duration
	runtimeDir       string
	pathDenyPatterns []*regexp.Regexp // always-on path-based denials (DenyPaths)
	pathDenyRoots    []string         // raw deny roots for nested workspace exemptions
	denyExemptions   []string         // substrings that exempt a command from deny
	restrict         bool
	secureCLIStore   store.SecureCLIStore // nil = no credentialed exec
}

// NewExecTool creates an exec tool that runs commands directly on the host.
func NewExecTool(workspace string, restrict bool) *ExecTool {
	return &ExecTool{
		workspace: workspace,
		timeout:   60 * time.Second,
		restrict:  restrict,
	}
}

// SetSandboxKey is a no-op; sandbox key is now read from ctx (thread-safe).
func (t *ExecTool) SetSandboxKey(key string) {}

// DenyPaths adds always-on deny patterns that block commands referencing the given paths.
// These are NOT configurable via deny groups — they always apply regardless of group config.
func (t *ExecTool) DenyPaths(paths ...string) {
	for _, p := range paths {
		escaped := regexp.QuoteMeta(p)
		t.pathDenyPatterns = append(t.pathDenyPatterns, regexp.MustCompile(escaped))
		t.pathDenyRoots = append(t.pathDenyRoots, p)
	}
}

// AllowPathExemptions adds path prefixes that exempt a command from deny pattern matches.
// Each shell argument is checked individually — commands like "cat .goclaw/skills-store/tool.py"
// are exempt because the argument ".goclaw/skills-store/tool.py" starts with the prefix.
func (t *ExecTool) AllowPathExemptions(prefixes ...string) {
	t.denyExemptions = append(t.denyExemptions, prefixes...)
}

// normalizeCommand applies NFKC Unicode normalization and strips zero-width
// characters before deny pattern matching, preventing Unicode-based bypasses.
func normalizeCommand(s string) string {
	// NFKC normalization: folds compatibility characters (e.g. fullwidth letters)
	s = norm.NFKC.String(s)
	// Strip zero-width characters that are invisible but can fragment tokens
	s = strings.NewReplacer(
		"\u200b", "", // zero-width space
		"\u200c", "", // zero-width non-joiner
		"\u200d", "", // zero-width joiner
		"\u2060", "", // word joiner
		"\ufeff", "", // BOM / zero-width no-break space
	).Replace(s)
	return s
}

// SetApprovalManager is kept for compatibility; exec no longer uses approval gating.
func (t *ExecTool) SetApprovalManager(mgr *ExecApprovalManager, agentID string) {
	_ = mgr
	_ = agentID
}

// SetSecureCLIStore sets the credential store for credentialed exec.
func (t *ExecTool) SetSecureCLIStore(s store.SecureCLIStore) {
	t.secureCLIStore = s
}

// SetRuntimeDir configures the writable runtime directory used for plugin
// package shims. The path is injected into each command's PATH only, so the
// parent process environment stays clean.
func (t *ExecTool) SetRuntimeDir(runtimeDir string) {
	t.runtimeDir = strings.TrimSpace(runtimeDir)
}

// HasSecureCLIStore reports whether a credential store is wired.
// Intended for wiring-check tests that verify subagent ExecTools also enforce
// the secure-CLI gate (Red Team F3).
func (t *ExecTool) HasSecureCLIStore() bool {
	return t.secureCLIStore != nil
}

func (t *ExecTool) Name() string { return "exec" }
func (t *ExecTool) Description() string {
	return "Execute a shell command and return its output. Commands are safety-checked, time-limited, and output-capped."
}
func (t *ExecTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"command": map[string]any{
				"type":        "string",
				"description": "The shell command to execute. It is checked for safety, time-limited, and output-capped.",
			},
			"working_dir": map[string]any{
				"type":        "string",
				"description": "Working directory for the command. Relative paths resolve from this directory; absolute paths must stay inside the agent's file access root.",
			},
		},
		"required": []string{"command"},
	}
}

func (t *ExecTool) Execute(ctx context.Context, args map[string]any) *Result {
	command, _ := args["command"].(string)
	if command == "" {
		return StructuredErrorResult(execErrorInvalidArguments, "command is required", map[string]any{
			"argument":  "command",
			"retryable": false,
		})
	}

	// Reject NUL bytes — they cause silent shell truncation enabling injection.
	if strings.ContainsRune(command, '\x00') {
		return StructuredErrorResult(execErrorInvalidArguments, "command contains invalid NUL byte", map[string]any{
			"argument":  "command",
			"retryable": false,
		})
	}

	// Normalize command before all deny checks: NFKC + zero-width strip prevents
	// Unicode-based pattern bypass while preserving functional command content.
	normalizedCommand := normalizeCommand(command)

	// Resolve deny patterns: per-agent overrides from context, fallback to all defaults.
	denyOverrides := store.ShellDenyGroupsFromContext(ctx)
	groupPatterns := ResolveDenyPatterns(denyOverrides)

	// Combine group-based patterns + always-on path denials.
	allPatterns := make([]*regexp.Regexp, 0, len(groupPatterns)+len(t.pathDenyPatterns))
	allPatterns = append(allPatterns, groupPatterns...)
	allPatterns = append(allPatterns, t.pathDenyPatterns...)
	exemptions := append([]string{}, t.denyExemptions...)
	exemptions = append(exemptions, t.dynamicPathExemptions(ctx)...)

	// Check for dangerous commands (applies to both host and sandbox).
	wordFields := parseExecCommandWords(normalizedCommand)
	pathBaseDir := ToolWorkspaceFromCtx(ctx)
	if pathBaseDir == "" {
		pathBaseDir = t.workspace
	}
	for _, pattern := range allPatterns {
		if pattern.MatchString(normalizedCommand) {
			// Check if exemption applies. Only exempt if EVERY field that
			// individually matches the deny pattern is covered by an exemption.
			// This prevents pipe/comment bypass: "cat /app/data/skills-store/x | cat /app/data/secret"
			// — the second field matches deny but has no exemption → denied.
			// Strips surrounding quotes (LLMs often quote paths) and rejects
			// path traversal ("..") to prevent exemption escape.
			exempt := false
			trimmed := strings.TrimSpace(normalizedCommand)
			fields := wordFields
			if len(fields) == 0 {
				fields = strings.Fields(trimmed)
			}
			matchingFields := 0
			exemptFields := 0
			for _, field := range fields {
				clean := strings.TrimSpace(field)
				if !pattern.MatchString(clean) {
					continue // field doesn't trigger this deny pattern
				}
				matchingFields++
				if matchesAnyPathExemption(clean, exemptions, pathBaseDir) {
					exemptFields++
				}
			}
			// Exempt only if at least one field matched AND all matched fields are exempt.
			if matchingFields > 0 && exemptFields == matchingFields {
				exempt = true
			}
			if exempt {
				continue
			}

			return StructuredErrorResult(execErrorPolicyBlocked,
				fmt.Sprintf("command denied by safety policy: matches pattern %s", pattern.String()),
				map[string]any{
					"matched_pattern": pattern.String(),
					"retryable":       false,
					"suggestion":      "Use a safer command that avoids blocked shell patterns.",
				})
		}
	}

	// File-access root ceiling: reject commands that reference local paths
	// outside the configured agent file root.
	if err := validateExecPathScope(normalizedCommand, pathBaseDir); err != nil {
		return StructuredErrorResult(execErrorPathScopeDenied, err.Error(), map[string]any{
			"working_dir": pathBaseDir,
			"retryable":   false,
			"suggestion":  "Use only files inside the agent file access root.",
		})
	}

	// Credentialed exec: if command matches a configured binary, use Direct Exec Mode.
	// This bypasses the shell layer and runs the configured binary directly.
	if cred, binary, cmdArgs := t.lookupCredentialedBinary(ctx, command); cred != nil {
		cwd := ToolWorkspaceFromCtx(ctx)
		if cwd == "" {
			cwd = t.workspace
		}
		if wd, _ := args["working_dir"].(string); wd != "" {
			base := ToolWorkspaceFromCtx(ctx)
			if base == "" {
				base = t.workspace
			}
			if resolved, err := resolvePathWithinFileAccessRoot(wd, base); err == nil {
				cwd = resolved
			}
		}
		return t.executeCredentialed(ctx, cred, binary, cmdArgs, cwd, command)
	}

	// Use per-user workspace from context if available, fallback to struct field.
	// The context workspace is tenant-scoped; t.workspace is the global (master) workspace.
	cwd := ToolWorkspaceFromCtx(ctx)
	if cwd == "" {
		cwd = t.workspace
	}
	if wd, _ := args["working_dir"].(string); wd != "" {
		wsBase := ToolWorkspaceFromCtx(ctx)
		if wsBase == "" {
			wsBase = t.workspace
		}
		resolved, err := resolvePathWithinFileAccessRoot(wd, wsBase)
		if err != nil {
			return StructuredErrorResult(execErrorWorkingDirInvalid, err.Error(), map[string]any{
				"working_dir": wd,
				"retryable":   false,
				"suggestion":  "Choose a working directory inside the current workspace.",
			})
		}
		cwd = resolved
	}

	// Host execution only. Command execution no longer routes through sandbox.
	command = rewriteExecInterpreterWorkspaceScriptPath(command, cwd, ToolTeamWorkspaceFromCtx(ctx))
	return t.executeOnHost(ctx, command, cwd)
}

// matchesAny checks if a command matches any pattern in the list.
func matchesAny(command string, patterns []*regexp.Regexp) bool {
	for _, p := range patterns {
		if p.MatchString(command) {
			return true
		}
	}
	return false
}

// executeOnHost runs a command directly on the host (original behavior).
// ctx cancellation (e.g. agent abort) triggers SIGTERM → 3s grace → SIGKILL on the
// entire process group so forked children are also cleaned up (no orphans).
func (t *ExecTool) executeOnHost(ctx context.Context, command, cwd string) *Result {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	// Use plain exec.Command (not CommandContext) so we control the kill sequence.
	// CommandContext would SIGKILL only the direct child, leaving forked grandchildren alive.
	// Route through the platform shell: cmd.exe on Windows, sh on POSIX.
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = cwd

	cmd.Env = baseHostExecEnv(t.runtimeDir)

	// Place the child in its own process group so killProcessGroup(-pgid, sig)
	// reaches the shell and all of its forked children.
	setProcessGroup(cmd)

	// Limit output to 1MB to prevent OOM from runaway commands.
	stdout := &limitedBuffer{max: 1 << 20}
	stderr := &limitedBuffer{max: 1 << 20}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return StructuredErrorResult(execErrorCommandStartFailed, fmt.Sprintf("failed to start command: %v", err), map[string]any{
			"working_dir": cwd,
			"retryable":   false,
		})
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		// Normal completion (success or non-zero exit).
		return buildHostResult(err, stdout, stderr, ctx, t.timeout)

	case <-ctx.Done():
		// Context cancelled or timed out — kill the process group gracefully then forcefully.
		_ = killProcessGroup(cmd, syscallSIGTERM)
		select {
		case <-done:
			// Exited cleanly after SIGTERM.
		case <-time.After(3 * time.Second):
			// Still alive after grace period — force kill.
			_ = killProcessGroup(cmd, syscallSIGKILL)
			<-done
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return StructuredErrorResult(execErrorTimeout, fmt.Sprintf("command timed out after %s", t.timeout), map[string]any{
				"timeout_seconds": int(t.timeout.Seconds()),
				"working_dir":     cwd,
				"retryable":       true,
			})
		}
		return StructuredErrorResult(execErrorAborted, "command aborted", map[string]any{
			"working_dir": cwd,
			"retryable":   true,
		})
	}
}

// buildHostResult formats the result of a completed host command execution.
func buildHostResult(err error, stdout, stderr *limitedBuffer, ctx context.Context, timeout time.Duration) *Result {
	var result string
	if stdout.Len() > 0 {
		result = stdout.String()
	}
	if stderr.Len() > 0 {
		if result != "" {
			result += "\n"
		}
		result += "STDERR:\n" + stderr.String()
	}

	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return StructuredErrorResult(execErrorTimeout, fmt.Sprintf("command timed out after %s", timeout), map[string]any{
				"timeout_seconds": int(timeout.Seconds()),
				"retryable":       true,
			})
		}
		if result == "" {
			result = err.Error()
		}
		code, meta := classifyHostExecFailure(err, result)
		return StructuredErrorResult(code, result, meta)
	}

	if result == "" {
		result = "(command completed with no output)"
	}
	return SilentResult(capExecOutput(result, execMaxOutputChars))
}

func classifyHostExecFailure(err error, output string) (string, map[string]any) {
	meta := map[string]any{
		"retryable": false,
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitCode := exitErr.ExitCode()
		meta["exit_code"] = exitCode
		lower := strings.ToLower(output)
		switch {
		case exitCode == 127 || strings.Contains(lower, "not found"):
			meta["suggestion"] = "Verify the command name and PATH."
			return execErrorCommandNotFound, meta
		case exitCode == 126 || strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted"):
			meta["suggestion"] = "Check file permissions and executable bits before retrying."
			return execErrorPermissionDenied, meta
		default:
			meta["suggestion"] = "Inspect STDERR and the exit code to determine the failing subcommand."
			return execErrorNonZeroExit, meta
		}
	}
	meta["suggestion"] = "Check command syntax and the current environment before retrying."
	return execErrorCommandStartFailed, meta
}

// limitedBuffer caps output to prevent OOM from runaway commands.
type limitedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (lb *limitedBuffer) Write(p []byte) (int, error) {
	if lb.truncated {
		return len(p), nil
	}
	remaining := lb.max - lb.buf.Len()
	if remaining <= 0 {
		lb.truncated = true
		return len(p), nil
	}
	if len(p) > remaining {
		lb.buf.Write(p[:remaining])
		lb.truncated = true
		return len(p), nil
	}
	return lb.buf.Write(p)
}

func (lb *limitedBuffer) String() string {
	s := lb.buf.String()
	if lb.truncated {
		s += "\n[output truncated at 1MB]"
	}
	return s
}

func (lb *limitedBuffer) Len() int { return lb.buf.Len() }
