package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/webdavmount"
)

// EditTool performs search-and-replace edits on files.
// Supports context file interceptor and host filesystem access.
type EditTool struct {
	workspace       string
	restrict        bool
	allowedPrefixes []string // extra allowed path prefixes (cross-drive on Windows)
	deniedPrefixes  []string // path prefixes to deny access to (e.g. .goclaw)
	contextFileIntc *ContextFileInterceptor
	memIntc         *MemoryInterceptor
	webdavResolver  func(context.Context) []webdavmount.MountInfo
	vaultIntc       *VaultInterceptor
	permStore       store.ConfigPermissionStore // nil = no group write restriction
}

func (t *EditTool) SetVaultInterceptor(v *VaultInterceptor) { t.vaultIntc = v }

// AllowPaths adds extra path prefixes that edit is allowed to access
// even when restrict_to_workspace is true (e.g. cross-drive on Windows).
func (t *EditTool) AllowPaths(prefixes ...string) {
	t.allowedPrefixes = append(t.allowedPrefixes, prefixes...)
}

// DenyPaths adds path prefixes that edit must reject.
func (t *EditTool) DenyPaths(prefixes ...string) {
	t.deniedPrefixes = append(t.deniedPrefixes, prefixes...)
}

func (t *EditTool) SetContextFileInterceptor(intc *ContextFileInterceptor) {
	t.contextFileIntc = intc
}

func (t *EditTool) SetMemoryInterceptor(intc *MemoryInterceptor) {
	t.memIntc = intc
}

// SetWebDAVResolver enables mounted WebDAV resolution for /mnt/<mount>/... paths.
func (t *EditTool) SetWebDAVResolver(fn func(context.Context) []webdavmount.MountInfo) {
	t.webdavResolver = fn
}

// SetConfigPermStore enables group write permission checks.
func (t *EditTool) SetConfigPermStore(s store.ConfigPermissionStore) {
	t.permStore = s
}

func NewEditTool(workspace string, restrict bool) *EditTool {
	return &EditTool{workspace: workspace, restrict: restrict}
}

func (t *EditTool) SetSandboxKey(key string) {}

func (t *EditTool) Name() string { return "edit" }
func (t *EditTool) Description() string {
	return "Edit a file by replacing exact text matches. Use old_string/new_string for precise edits without rewriting the entire file."
}

func (t *EditTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "File path. Relative paths resolve from the working directory; absolute paths must stay inside the agent's file access root.",
			},
			"old_string": map[string]any{
				"type":        "string",
				"description": "Exact text to find (must match uniquely unless replace_all is true)",
			},
			"new_string": map[string]any{
				"type":        "string",
				"description": "Replacement text",
			},
			"replace_all": map[string]any{
				"type":        "boolean",
				"description": "Replace all occurrences (default: false, requires unique match)",
			},
			"preview": map[string]any{
				"type":        "boolean",
				"description": "Preview the exact edit without writing it. Returns a change_id that can be confirmed later.",
			},
			"require_confirm": map[string]any{
				"type":        "boolean",
				"description": "Prepare the edit and require a later confirm_change_id call before applying it.",
			},
			"confirm_change_id": map[string]any{
				"type":        "string",
				"description": "Apply a previously previewed edit by change_id.",
			},
		},
	}
}

func (t *EditTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	oldStr, _ := args["old_string"].(string)
	newStr, _ := args["new_string"].(string)
	replaceAll, _ := args["replace_all"].(bool)
	preview, _ := args["preview"].(bool)
	requireConfirm, _ := args["require_confirm"].(bool)
	confirmChangeID, _ := args["confirm_change_id"].(string)

	if confirmChangeID != "" {
		return t.confirmChange(ctx, confirmChangeID)
	}

	if path == "" {
		return ErrorResult("path is required")
	}
	if oldStr == "" {
		return ErrorResult("old_string is required")
	}
	if oldStr == newStr {
		return ErrorResult("old_string and new_string are identical")
	}
	if err := rejectDreamingPath(path); err != nil {
		return ErrorResult(err.Error())
	}

	// Group write permission check
	if t.permStore != nil {
		if err := store.CheckFileWriterPermission(ctx, t.permStore); err != nil {
			return ErrorResult(err.Error())
		}
	}

	if preview || requireConfirm {
		if _, ok := isContextFile(path, t.workspace); ok || (t.memIntc != nil && isMemoryPath(path, effectiveWorkspace(ctx, t.workspace))) {
			return mutationUnsupportedResult(t.Name(), path)
		}
	}

	// Virtual FS: context files
	if !preview && !requireConfirm && t.contextFileIntc != nil {
		if content, handled, err := t.contextFileIntc.ReadFile(ctx, path); handled {
			if err != nil {
				return ErrorResult(fmt.Sprintf("failed to read context file: %v", err))
			}
			if content == "" {
				return ErrorResult(fmt.Sprintf("context file not found: %s", path))
			}
			newContent, result := applyEditWithFallbacks(content, oldStr, newStr, replaceAll)
			if result != nil {
				return result
			}
			if _, err := t.contextFileIntc.WriteFile(ctx, path, newContent); err != nil {
				return ErrorResult(fmt.Sprintf("failed to write context file: %v", err))
			}
			return SilentResult(fmt.Sprintf("Context file edited: %s", path))
		}
	}

	// Virtual FS: memory files
	if !preview && !requireConfirm && t.memIntc != nil {
		if content, handled, err := t.memIntc.ReadFile(ctx, path); handled {
			if err != nil {
				return ErrorResult(fmt.Sprintf("failed to read memory file: %v", err))
			}
			if content == "" {
				return ErrorResult(fmt.Sprintf("memory file not found: %s", path))
			}
			newContent, result := applyEditWithFallbacks(content, oldStr, newStr, replaceAll)
			if result != nil {
				return result
			}
			mwr, err := t.memIntc.WriteFile(ctx, path, newContent, false)
			if err != nil {
				return ErrorResult(fmt.Sprintf("failed to write memory file: %v", err))
			}
			msg := fmt.Sprintf("Memory file edited: %s", path)
			if mwr.KGTriggered {
				msg += "\n\n[Knowledge graph extraction triggered in background. The knowledge system may take a moment to fully update with new entities and relationships.]"
			}
			return SilentResult(msg)
		}
	}

	target, err := t.resolveMutationTarget(ctx, path)
	if err != nil {
		return ErrorResult(err.Error())
	}
	content, exists, err := target.read(ctx)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if !exists {
		return ErrorResult("failed to read file: file does not exist")
	}
	newContent, result := applyEditWithFallbacks(content, oldStr, newStr, replaceAll)
	if result != nil {
		return result
	}
	count := strings.Count(content, oldStr)
	record := &mutationRecord{
		Tool:          t.Name(),
		Operation:     mutationOpEdit,
		Status:        mutationStatusApplied,
		TargetKind:    target.kind,
		RequestedPath: path,
		ResolvedPath:  target.resolvedPath,
		BeforeExists:  true,
		AfterExists:   true,
		ReplaceCount:  count,
	}
	if preview || requireConfirm {
		if requireConfirm {
			record.Status = mutationStatusConfirmationRequired
		} else {
			record.Status = mutationStatusPreviewReady
		}
		if err := defaultMutationJournal.create(record, content, newContent); err != nil {
			return ErrorResult(fmt.Sprintf("failed to prepare change preview: %v", err))
		}
		return mutationResult(record.Status, record, content, newContent, map[string]any{
			"replace_all": replaceAll,
		})
	}
	if err := defaultMutationJournal.create(record, content, newContent); err != nil {
		return ErrorResult(fmt.Sprintf("failed to record change: %v", err))
	}
	return t.applyChange(ctx, target, record, content, newContent)
}

func (t *EditTool) resolveWebDAVMount(ctx context.Context, resolved string) (string, bool, *webdavmount.Client) {
	if t.webdavResolver == nil {
		return "", false, nil
	}
	for _, mount := range t.webdavResolver(ctx) {
		if rel, ok := webdavmount.RelPath(resolved, mount.MountName); ok {
			client, err := webdavmount.NewClient(webdavmount.Config{
				IP:        mount.IP,
				Port:      mount.Port,
				DAVSuffix: mount.DAVSuffix,
				Username:  mount.Username,
				Password:  mount.Password,
				MountName: mount.MountName,
			})
			if err != nil {
				return "", true, nil
			}
			return rel, true, client
		}
	}
	return "", false, nil
}

func (t *EditTool) resolveMutationTarget(ctx context.Context, path string) (*mutationTarget, error) {
	workspace := ToolWorkspaceFromCtx(ctx)
	if workspace == "" {
		workspace = t.workspace
	}
	allowed := allowedWriteWithTeamWorkspace(ctx, t.allowedPrefixes)
	resolved, err := resolvePathWithAllowed(path, workspace, effectiveRestrict(ctx, t.restrict), allowed)
	if err != nil {
		return nil, err
	}
	if err := checkDeniedPath(resolved, t.workspace, t.deniedPrefixes); err != nil {
		return nil, err
	}

	if remotePath, ok, client := t.resolveWebDAVMount(ctx, resolved); ok {
		if client == nil {
			return nil, fmt.Errorf("failed to resolve webdav client")
		}
		return &mutationTarget{
			kind:          mutationTargetWebDAV,
			requestedPath: path,
			resolvedPath:  resolved,
			read: func(ctx context.Context) (string, bool, error) {
				data, err := client.ReadFile(ctx, remotePath)
				if err != nil {
					if os.IsNotExist(err) {
						return "", false, nil
					}
					return "", false, fmt.Errorf("failed to read webdav file: %v", err)
				}
				return string(data), true, nil
			},
			write: func(ctx context.Context, content string) error {
				return client.WriteFile(ctx, remotePath, []byte(content), false)
			},
			delete: func(ctx context.Context) error {
				return client.DeleteFile(ctx, remotePath)
			},
		}, nil
	}

	return &mutationTarget{
		kind:          mutationTargetHostFS,
		requestedPath: path,
		resolvedPath:  resolved,
		read: func(context.Context) (string, bool, error) {
			data, err := os.ReadFile(resolved)
			if err != nil {
				if os.IsNotExist(err) {
					return "", false, nil
				}
				return "", false, fmt.Errorf("failed to read file: %v", err)
			}
			return string(data), true, nil
		},
		write: func(ctx context.Context, content string) error {
			if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
				return fmt.Errorf("failed to create directory: %v", err)
			}
			if err := os.WriteFile(resolved, []byte(content), 0o644); err != nil {
				return fmt.Errorf("failed to write file: %v", err)
			}
			return nil
		},
		delete: func(ctx context.Context) error {
			if err := os.Remove(resolved); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("failed to delete file: %v", err)
			}
			return nil
		},
		afterApply: func(ctx context.Context, action string, content string) {
			if action == "write" && t.vaultIntc != nil {
				go t.vaultIntc.AfterWrite(context.WithoutCancel(ctx), resolved, content)
			}
		},
	}, nil
}

func (t *EditTool) confirmChange(ctx context.Context, changeID string) *Result {
	record, err := defaultMutationJournal.load(changeID)
	if err != nil {
		return StructuredErrorResult("change_not_found", err.Error(), map[string]any{"change_id": changeID})
	}
	if record.Tool != t.Name() {
		return StructuredErrorResult("change_tool_mismatch", "change was created by a different tool", map[string]any{
			"change_id": changeID,
			"tool":      record.Tool,
		})
	}
	if record.Status != mutationStatusPreviewReady && record.Status != mutationStatusConfirmationRequired {
		return StructuredErrorResult("change_not_pending", "change is not pending confirmation", map[string]any{
			"change_id": changeID,
			"status":    record.Status,
		})
	}
	target, err := t.resolveMutationTarget(ctx, record.RequestedPath)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if target.resolvedPath != record.ResolvedPath || target.kind != record.TargetKind {
		return mutationConflictResult(changeID, record.RequestedPath, "change target no longer resolves to the same location")
	}
	beforeContent, err := defaultMutationJournal.readBefore(record)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to load change snapshot: %v", err))
	}
	afterContent, err := defaultMutationJournal.readAfter(record)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to load change snapshot: %v", err))
	}
	record.Status = mutationStatusApplied
	return t.applyChange(ctx, target, record, beforeContent, afterContent)
}

func (t *EditTool) applyChange(ctx context.Context, target *mutationTarget, record *mutationRecord, beforeContent, afterContent string) *Result {
	currentContent, currentExists, err := target.read(ctx)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if !currentExists {
		return mutationConflictResult(record.ID, record.RequestedPath, "file no longer exists")
	}
	if hashMutationContent(currentContent) != record.BeforeHash {
		return mutationConflictResult(record.ID, record.RequestedPath, "file content changed since preview was prepared")
	}
	if err := target.write(ctx, afterContent); err != nil {
		return ErrorResult(err.Error())
	}
	if target.afterApply != nil {
		target.afterApply(ctx, "write", afterContent)
	}
	record.Status = mutationStatusApplied
	if err := defaultMutationJournal.save(record); err != nil {
		return ErrorResult(fmt.Sprintf("change applied but journal update failed: %v", err))
	}
	return mutationResult(mutationStatusApplied, record, beforeContent, afterContent, nil)
}

// applyEdit performs the search-and-replace. Returns (newContent, nil) on success
// or ("", errorResult) on failure.
func applyEdit(content, oldStr, newStr string, replaceAll bool) (string, *Result) {
	count := strings.Count(content, oldStr)
	if count == 0 {
		return "", ErrorResult("old_string not found in file")
	}
	if !replaceAll && count > 1 {
		return "", ErrorResult(fmt.Sprintf("old_string found %d times — use replace_all=true or provide a more specific match", count))
	}

	if replaceAll {
		return strings.ReplaceAll(content, oldStr, newStr), nil
	}
	return strings.Replace(content, oldStr, newStr, 1), nil
}

// applyEditWithFallbacks behaves like applyEdit but tolerates newline-only
// mismatches and markdown-style wrappers. It first attempts exact matching,
// then retries on a normalized newline representation, then applies a wider
// fuzzy match that ignores common markdown/list decoration.
func applyEditWithFallbacks(content, oldStr, newStr string, replaceAll bool) (string, *Result) {
	if newContent, result := applyEdit(content, oldStr, newStr, replaceAll); result == nil {
		return newContent, nil
	}

	normContent := normalizeEditText(content)
	normOld := normalizeEditText(oldStr)
	normNew := normalizeEditText(newStr)

	newContent, result := applyEdit(normContent, normOld, normNew, replaceAll)
	if result == nil {
		return restoreEditTextStyle(content, newContent), nil
	}

	if fuzzyContent, ok := applyEditMemoryFuzzy(content, oldStr, newStr, replaceAll); ok {
		return fuzzyContent, nil
	}

	// Idempotent retry: if another run already applied the replacement, treat
	// the edit as successful instead of surfacing a stale-match failure.
	if !strings.Contains(content, oldStr) && strings.Contains(content, newStr) {
		return content, nil
	}

	return "", ErrorResult("old_string not found in file")
}

// applyEditMemoryFriendly is kept for test compatibility.
func applyEditMemoryFriendly(content, oldStr, newStr string, replaceAll bool) (string, *Result) {
	return applyEditWithFallbacks(content, oldStr, newStr, replaceAll)
}

func normalizeEditText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func restoreEditTextStyle(original, updated string) string {
	if strings.Contains(original, "\r\n") {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}
	return updated
}

type matchSpan struct {
	start int
	end   int
}

func applyEditMemoryFuzzy(content, oldStr, newStr string, replaceAll bool) (string, bool) {
	contentLines := splitLinesWithEndings(content)
	oldLines := splitLinesWithEndings(normalizeEditText(oldStr))
	if len(oldLines) == 0 {
		return "", false
	}
	matchLen := len(oldLines)
	normOld := normalizeMemoryEditBlock(strings.Join(stripLineEndings(oldLines), "\n"))
	var matches []matchSpan
	for i := 0; i+matchLen <= len(contentLines); i++ {
		block := strings.Join(stripLineEndings(contentLines[i:i+matchLen]), "\n")
		if normalizeMemoryEditBlock(block) == normOld {
			matches = append(matches, matchSpan{start: i, end: i + matchLen})
		}
	}

	if len(matches) == 0 {
		return "", false
	}
	if !replaceAll && len(matches) > 1 {
		return "", false
	}

	newText := normalizeEditText(newStr)
	if matchLen == 1 {
		return applyEditMemoryFuzzySingleLine(contentLines, matches, newText, replaceAll)
	}

	if len(matches) > 1 && replaceAll {
		var out []string
		last := 0
		for _, m := range matches {
			out = append(out, contentLines[last:m.start]...)
			repl := restoreEditTextStyle(strings.Join(contentLines[m.start:m.end], ""), newText)
			out = append(out, splitLinesWithEndings(repl)...)
			last = m.end
		}
		out = append(out, contentLines[last:]...)
		return strings.Join(out, ""), true
	}

	m := matches[0]
	var out []string
	out = append(out, contentLines[:m.start]...)
	repl := restoreEditTextStyle(strings.Join(contentLines[m.start:m.end], ""), newText)
	out = append(out, splitLinesWithEndings(repl)...)
	out = append(out, contentLines[m.end:]...)
	return strings.Join(out, ""), true
}

func applyEditMemoryFuzzySingleLine(contentLines []string, matches []matchSpan, newText string, replaceAll bool) (string, bool) {
	var out []string
	last := 0
	for _, m := range matches {
		out = append(out, contentLines[last:m.start]...)
		repl := replaceSingleMemoryLine(contentLines[m.start], newText)
		out = append(out, repl)
		last = m.end
		if !replaceAll {
			break
		}
	}
	if !replaceAll {
		if len(matches) == 0 {
			return "", false
		}
		m := matches[0]
		out = append(out, contentLines[m.end:]...)
		return strings.Join(out, ""), true
	}
	out = append(out, contentLines[last:]...)
	return strings.Join(out, ""), true
}

func replaceSingleMemoryLine(originalLine, newText string) string {
	lineBody := strings.TrimRight(originalLine, "\r\n")
	lineEnding := originalLine[len(lineBody):]

	leading := leadingListMarkerRe.FindString(lineBody)
	remainder := strings.TrimSpace(strings.TrimPrefix(lineBody, leading))
	_ = remainder

	repl := strings.TrimSpace(newText)
	if leading != "" && !leadingListMarkerRe.MatchString(repl) {
		repl = leading + repl
	}
	return restoreEditTextStyle(lineBody, repl) + lineEnding
}

func splitLinesWithEndings(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func stripLineEndings(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimRight(line, "\r\n"))
	}
	return out
}

var leadingListMarkerRe = regexp.MustCompile(`^\s*(?:[-*+>]\s+|\d+[.)]\s+)`)

func normalizeMemoryEditBlock(s string) string {
	s = normalizeEditText(s)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = normalizeMemoryEditLine(line)
	}
	return strings.Join(lines, "\n")
}

func normalizeMemoryEditLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "：", ":")
	s = leadingListMarkerRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	return strings.ToLower(s)
}
