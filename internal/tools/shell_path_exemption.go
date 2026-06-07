package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	shellwords "github.com/mattn/go-shellwords"
)

type execCommandKind int

const (
	execCommandGeneric execCommandKind = iota
	execCommandInterpreter
	execCommandNetworkClient
)

type execCommandDescriptor struct {
	kind       execCommandKind
	commandIdx int
	skip       map[int]struct{}
	validate   map[int]struct{}
}

// dynamicPathExemptions builds runtime exemptions for the active user's workspace
// upload directories and team workspace root. Only exempts paths that are nested
// under a denied root — paths outside deny roots don't need exemptions.
func (t *ExecTool) dynamicPathExemptions(ctx context.Context) []string {
	var exemptions []string
	seen := make(map[string]struct{}, 4)
	workspace := ToolWorkspaceFromCtx(ctx)
	teamWorkspace := ToolTeamWorkspaceFromCtx(ctx)

	var dirs []string
	if teamWorkspace != "" {
		dirs = append(dirs, teamWorkspace)
	}
	if workspace != "" && filepath.Clean(workspace) != filepath.Clean(teamWorkspace) {
		dirs = append(dirs, filepath.Join(workspace, ".uploads"))
		dirs = append(dirs, filepath.Join(workspace, "uploads"))
	}

	for _, dir := range dirs {
		if dir == "" || strings.Contains(dir, "..") {
			continue
		}
		for _, variant := range pathAliasVariants(filepath.Clean(dir)) {
			if !t.isNestedUnderDeniedRoot(variant) {
				continue
			}
			for _, ex := range []string{variant, variant + string(filepath.Separator)} {
				if _, ok := seen[ex]; ok {
					continue
				}
				seen[ex] = struct{}{}
				exemptions = append(exemptions, ex)
			}
		}
	}
	return exemptions
}

// pathAliasVariants returns the path plus any known runtime alias mappings.
// On the claw server, /app/workspace is symlinked to /app/.goclaw at runtime,
// so both forms may appear in LLM-generated commands for the same physical path.
func pathAliasVariants(path string) []string {
	variants := []string{path}
	for _, mapping := range [][2]string{
		{"/app/workspace", "/app/.goclaw"},
		{"/app/.goclaw", "/app/workspace"},
	} {
		from, to := mapping[0], mapping[1]
		if path == from {
			variants = append(variants, to)
			continue
		}
		if strings.HasPrefix(path, from+string(filepath.Separator)) {
			variants = append(variants, to+strings.TrimPrefix(path, from))
		}
	}
	return variants
}

// isNestedUnderDeniedRoot checks whether path sits inside any of the configured
// deny roots. Supports both absolute roots (prefix match) and relative roots
// (e.g. ".goclaw/" — checked as a path component marker anywhere in path).
func (t *ExecTool) isNestedUnderDeniedRoot(path string) bool {
	for _, root := range t.pathDenyRoots {
		cleanRoot := filepath.Clean(root)
		if cleanRoot == "." || cleanRoot == string(filepath.Separator) {
			continue
		}
		if !filepath.IsAbs(cleanRoot) {
			marker := string(filepath.Separator) + cleanRoot + string(filepath.Separator)
			if strings.Contains(path, marker) {
				return true
			}
			continue
		}
		if path == cleanRoot {
			continue
		}
		if strings.HasPrefix(path, cleanRoot+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// matchesPathExemption checks if a resolved path falls under any exemption prefix.
func matchesPathExemption(path string, exemptions []string) bool {
	sep := string(filepath.Separator)
	for _, ex := range exemptions {
		if ex == "" {
			continue
		}
		if path == ex {
			return true
		}
		if strings.HasSuffix(ex, sep) {
			if strings.HasPrefix(path, ex) {
				return true
			}
			continue
		}
		if strings.HasPrefix(path, ex+sep) {
			return true
		}
	}
	return false
}

// parseExecCommandWords splits a shell command into words using go-shellwords,
// handling quoted strings correctly. The command is first segmented by shell
// operators (;|&<>) to avoid cross-segment quoting confusion.
func parseExecCommandWords(command string) []string {
	var words []string
	for _, segment := range splitExecCommandSegments(command) {
		parser := shellwords.NewParser()
		parser.ParseBacktick = false
		parser.ParseEnv = false

		segmentWords, err := parser.Parse(segment)
		if err != nil || len(segmentWords) == 0 {
			words = append(words, strings.Fields(segment)...)
			continue
		}
		words = append(words, segmentWords...)
	}
	if len(words) == 0 {
		return strings.Fields(command)
	}
	return words
}

// splitExecCommandSegments splits a command string at shell operators (;|&<>)
// while respecting single and double quotes. Each segment can then be safely
// parsed by go-shellwords independently.
func splitExecCommandSegments(command string) []string {
	var segments []string
	start := 0
	inSingle := false
	inDouble := false

	for i := 0; i < len(command); i++ {
		ch := command[i]
		switch {
		case inSingle:
			if ch == '\'' {
				inSingle = false
			}
		case inDouble:
			if ch == '\\' && i+1 < len(command) {
				i++
			} else if ch == '"' {
				inDouble = false
			}
		default:
			switch ch {
			case '\\':
				if i+1 < len(command) {
					i++
				}
			case '\'':
				inSingle = true
			case '"':
				inDouble = true
			case ';', '|', '&', '<', '>', '\n', '\r':
				if segment := strings.TrimSpace(command[start:i]); segment != "" {
					segments = append(segments, segment)
				}
				start = i + 1
			}
		}
	}

	if tail := strings.TrimSpace(command[start:]); tail != "" {
		segments = append(segments, tail)
	}
	return segments
}

// extractPathCandidates extracts potential file paths from a shell word,
// stripping prefixes like "file=@" or "--input=" to find the actual path.
func extractPathCandidates(word string) []string {
	if word == "" {
		return nil
	}

	queue := []string{word}
	seen := make(map[string]struct{}, 4)
	var out []string

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == "" {
			continue
		}
		if _, ok := seen[current]; ok {
			continue
		}
		seen[current] = struct{}{}
		if isIgnoredExecDevicePath(current) {
			continue
		}
		if looksLikePathCandidate(current) {
			out = append(out, current)
		}
		for _, sep := range []string{"=", "@"} {
			if idx := strings.Index(current, sep); idx >= 0 && idx+1 < len(current) {
				queue = append(queue, current[idx+1:])
			}
		}
	}
	return out
}

// looksLikePathCandidate returns true if the string looks like a filesystem path.
func looksLikePathCandidate(s string) bool {
	if s == "" {
		return false
	}
	if filepath.IsAbs(s) {
		return true
	}
	return strings.HasPrefix(s, "./") ||
		strings.HasPrefix(s, "../") ||
		strings.HasPrefix(s, ".uploads/") ||
		strings.HasPrefix(s, ".goclaw/") ||
		strings.HasPrefix(s, "teams/") ||
		strings.HasPrefix(s, "tenants/") ||
		strings.HasPrefix(s, "~/") ||
		strings.Contains(s, string(filepath.Separator))
}

// canonicalizeExecPath resolves a path to its canonical absolute form,
// following symlinks where possible. Falls back to ancestor-based resolution
// for paths that don't fully exist yet.
func canonicalizeExecPath(path, baseDir string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(homeDir, strings.TrimPrefix(path, "~/"))
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	absPath, _ := filepath.Abs(filepath.Clean(path))
	if real, err := filepath.EvalSymlinks(absPath); err == nil {
		return real, nil
	}
	return resolveThroughExistingAncestors(absPath)
}

// matchesAnyPathExemption checks if any path candidate extracted from a shell
// word matches any exemption after canonicalization. Rejects path traversal.
func matchesAnyPathExemption(word string, exemptions []string, baseDir string) bool {
	for _, candidate := range extractPathCandidates(word) {
		if strings.Contains(candidate, "..") {
			continue
		}
		realCandidate, err := canonicalizeExecPath(candidate, baseDir)
		if err != nil {
			continue
		}
		for _, exemption := range exemptions {
			realExemption, err := canonicalizeExecPath(exemption, baseDir)
			if err != nil {
				continue
			}
			if matchesPathExemption(realCandidate, []string{realExemption}) {
				return true
			}
		}
	}
	return false
}

// validateExecPathScope rejects shell commands that reference paths outside
// the global file-access root. It recursively inspects nested command strings
// such as sh -c 'ls /usr/bin' so path escapes cannot bypass the check.
func validateExecPathScope(command, baseDir string) error {
	return validateExecPathScopeDepth(command, baseDir, 0)
}

func validateExecPathScopeDepth(command, baseDir string, depth int) error {
	if depth > 2 || strings.TrimSpace(command) == "" {
		return nil
	}

	words := parseExecCommandWords(command)
	if len(words) == 0 {
		return nil
	}

	desc, ok := describeExecCommand(words)
	if !ok {
		return nil
	}

	for i := desc.commandIdx; i < len(words); i++ {
		word := strings.TrimSpace(words[i])
		if word == "" {
			continue
		}
		if _, skip := desc.skip[i]; skip {
			continue
		}
		if !shouldValidateExecWord(desc, words, i) {
			continue
		}

		for _, candidate := range extractPathCandidates(word) {
			if isIgnoredExecDevicePath(candidate) {
				continue
			}
			if strings.Contains(candidate, "://") {
				continue
			}
			if desc.kind == execCommandNetworkClient && looksLikeRemotePath(candidate) {
				continue
			}
			realCandidate, err := canonicalizeExecPath(candidate, baseDir)
			if err != nil {
				continue
			}
			if err := ensureWithinFileAccessRoot(realCandidate); err != nil {
				return fmt.Errorf("command references path outside file access root: %s", candidate)
			}
		}

		if strings.ContainsAny(word, " \t") {
			if err := validateExecPathScopeDepth(word, baseDir, depth+1); err != nil {
				return err
			}
		}
	}

	return nil
}

func describeExecCommand(words []string) (execCommandDescriptor, bool) {
	start := 0
	for start < len(words) && isEnvAssignment(words[start]) {
		start++
	}
	if start >= len(words) {
		return execCommandDescriptor{}, false
	}

	desc := execCommandDescriptor{
		commandIdx: start,
		skip:       make(map[int]struct{}, 2),
		validate:   make(map[int]struct{}),
	}
	desc.skip[start] = struct{}{}
	actualCmdIdx := start
	if filepath.Base(words[start]) == "env" {
		for i := start + 1; i < len(words); i++ {
			if isEnvAssignment(words[i]) || strings.HasPrefix(words[i], "-") {
				continue
			}
			actualCmdIdx = i
			desc.skip[i] = struct{}{}
			break
		}
	}
	desc.commandIdx = actualCmdIdx
	desc.kind = classifyExecCommand(words[actualCmdIdx])
	desc.validate = collectValidatedArgIndices(desc.kind, words, actualCmdIdx)
	return desc, true
}

func classifyExecCommand(word string) execCommandKind {
	base := filepath.Base(word)
	switch {
	case isInterpreterCommand(base):
		return execCommandInterpreter
	case isNetworkCommand(base):
		return execCommandNetworkClient
	default:
		return execCommandGeneric
	}
}

func isInterpreterCommand(base string) bool {
	switch {
	case base == "python" || strings.HasPrefix(base, "python"):
		return true
	case base == "node":
		return true
	case base == "bash" || base == "sh" || base == "zsh":
		return true
	default:
		return false
	}
}

func isNetworkCommand(base string) bool {
	switch base {
	case "curl", "wget", "http", "https", "httpie":
		return true
	default:
		return false
	}
}

func collectValidatedArgIndices(kind execCommandKind, words []string, commandIdx int) map[int]struct{} {
	switch kind {
	case execCommandInterpreter:
		return collectInterpreterValidatedIndices(words, commandIdx)
	case execCommandNetworkClient:
		return collectNetworkValidatedIndices(words, commandIdx)
	default:
		return nil
	}
}

func shouldValidateExecWord(desc execCommandDescriptor, words []string, idx int) bool {
	switch desc.kind {
	case execCommandGeneric:
		return true
	case execCommandInterpreter, execCommandNetworkClient:
		_, ok := desc.validate[idx]
		return ok
	default:
		return true
	}
}

func collectInterpreterValidatedIndices(words []string, commandIdx int) map[int]struct{} {
	validate := make(map[int]struct{})
	for i := commandIdx + 1; i < len(words); i++ {
		word := strings.TrimSpace(words[i])
		if word == "" {
			continue
		}
		switch word {
		case "-c", "-m":
			return validate
		case "-":
			return validate
		}
		if strings.HasPrefix(word, "-") {
			continue
		}
		validate[i] = struct{}{}
		return validate
	}
	return validate
}

func collectNetworkValidatedIndices(words []string, commandIdx int) map[int]struct{} {
	validate := make(map[int]struct{})
	for i := commandIdx + 1; i < len(words); i++ {
		word := strings.TrimSpace(words[i])
		if word == "" {
			continue
		}
		if networkFlagNeedsLocalPath(word) {
			if i+1 < len(words) {
				validate[i+1] = struct{}{}
			}
			continue
		}
		if looksLikeExplicitLocalUpload(word) {
			validate[i] = struct{}{}
		}
	}
	return validate
}

func networkFlagNeedsLocalPath(flag string) bool {
	return slices.Contains([]string{
		"-T", "--upload-file",
		"-o", "--output",
		"-O", "--remote-name",
		"-K", "--config",
		"-E", "--cert",
		"--key", "--cacert",
		"-d", "--data", "--data-binary", "--data-raw", "--data-urlencode",
		"-F", "--form",
		"-i", "--input-file",
		"--post-file",
	}, flag)
}

func looksLikeExplicitLocalUpload(word string) bool {
	return strings.HasPrefix(word, "@") || strings.Contains(word, "=@")
}

func looksLikeRemotePath(candidate string) bool {
	if candidate == "" || !strings.HasPrefix(candidate, "/") {
		return false
	}
	if strings.HasPrefix(candidate, "/dev/") {
		return false
	}
	if strings.HasPrefix(candidate, "/tmp/") || strings.HasPrefix(candidate, "/var/") || strings.HasPrefix(candidate, "/usr/") || strings.HasPrefix(candidate, "/etc/") || strings.HasPrefix(candidate, "/home/") || strings.HasPrefix(candidate, "/Users/") || strings.HasPrefix(candidate, "/app/") || strings.HasPrefix(candidate, "/mnt/") {
		return false
	}
	return true
}

// isIgnoredExecDevicePath returns true for harmless process I/O device paths
// that should not be treated as file-access-root violations.
func isIgnoredExecDevicePath(path string) bool {
	switch filepath.Clean(path) {
	case "/dev/null", "/dev/stdout", "/dev/stderr":
		return true
	default:
		return false
	}
}

func isEnvAssignment(word string) bool {
	if word == "" || strings.ContainsAny(word, " \t") {
		return false
	}
	eq := strings.IndexByte(word, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		ch := word[i]
		if !(ch == '_' || ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' && i > 0) {
			return false
		}
	}
	return true
}
