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
		},
		"required": []string{"path", "old_string", "new_string"},
	}
}

func (t *EditTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	oldStr, _ := args["old_string"].(string)
	newStr, _ := args["new_string"].(string)
	replaceAll, _ := args["replace_all"].(bool)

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

	// Virtual FS: context files
	if t.contextFileIntc != nil {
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
	if t.memIntc != nil {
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

	// Host execution — use per-user workspace from context if available
	workspace := ToolWorkspaceFromCtx(ctx)
	if workspace == "" {
		workspace = t.workspace
	}
	allowed := allowedWriteWithTeamWorkspace(ctx, t.allowedPrefixes)
	resolved, err := resolvePathWithAllowed(path, workspace, effectiveRestrict(ctx, t.restrict), allowed)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if err := checkDeniedPath(resolved, t.workspace, t.deniedPrefixes); err != nil {
		return ErrorResult(err.Error())
	}

	if remotePath, ok, client := t.resolveWebDAVMount(ctx, resolved); ok {
		if client == nil {
			return ErrorResult("failed to resolve webdav client")
		}
		data, err := client.ReadFile(ctx, remotePath)
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to read webdav file: %v", err))
		}
		content := string(data)
		newContent, result := applyEditWithFallbacks(content, oldStr, newStr, replaceAll)
		if result != nil {
			return result
		}
		if err := client.WriteFile(ctx, remotePath, []byte(newContent), false); err != nil {
			return ErrorResult(fmt.Sprintf("failed to write webdav file: %v", err))
		}
		count := strings.Count(content, oldStr)
		return SilentResult(fmt.Sprintf("WebDAV file edited: %s (%d replacement(s))", path, count))
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to read file: %v", err))
	}

	content := string(data)
	newContent, result := applyEditWithFallbacks(content, oldStr, newStr, replaceAll)
	if result != nil {
		return result
	}

	if err := os.MkdirAll(filepath.Dir(resolved), 0755); err != nil {
		return ErrorResult(fmt.Sprintf("failed to create directory: %v", err))
	}

	if err := os.WriteFile(resolved, []byte(newContent), 0644); err != nil {
		return ErrorResult(fmt.Sprintf("failed to write file: %v", err))
	}

	if t.vaultIntc != nil {
		go t.vaultIntc.AfterWrite(context.WithoutCancel(ctx), resolved, newContent)
	}

	count := strings.Count(content, oldStr)
	return SilentResult(fmt.Sprintf("File edited: %s (%d replacement(s))", path, count))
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
