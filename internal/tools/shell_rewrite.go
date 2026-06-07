package tools

import (
	"path/filepath"
	"strings"
)

// rewriteExecInterpreterWorkspaceScriptPath rewrites interpreter script-entry paths
// that are already inside the current workspace or team workspace into relative
// paths. Keeping the scope narrow avoids changing the observable output of normal
// shell commands like printf/cat while still fixing the common "python3 /abs/script.py"
// failure pattern.
func rewriteExecInterpreterWorkspaceScriptPath(command, workspace, teamWorkspace string) string {
	words := parseExecCommandWords(command)
	if len(words) == 0 {
		return command
	}
	desc, ok := describeExecCommand(words)
	if !ok || desc.kind != execCommandInterpreter {
		return command
	}

	rewritten := false
	for idx := range desc.validate {
		word := words[idx]
		updated := rewriteExecWordAbsolutePath(word, workspace, teamWorkspace)
		if updated == word {
			continue
		}
		words[idx] = updated
		rewritten = true
	}
	if !rewritten {
		return command
	}
	return strings.Join(words, " ")
}

func rewriteExecWordAbsolutePath(word, workspace, teamWorkspace string) string {
	for _, candidate := range extractPathCandidates(word) {
		rel, ok := relativizeExecPathCandidate(candidate, workspace, teamWorkspace)
		if !ok {
			continue
		}
		if candidate == word {
			return rel
		}
		if strings.HasPrefix(word, "@"+candidate) {
			return "@" + rel
		}
		if strings.Contains(word, "=@"+candidate) {
			return strings.Replace(word, "=@"+candidate, "=@"+rel, 1)
		}
		if strings.Contains(word, "="+candidate) {
			return strings.Replace(word, "="+candidate, "="+rel, 1)
		}
	}
	return word
}

func relativizeExecPathCandidate(candidate, workspace, teamWorkspace string) (string, bool) {
	if candidate == "" || !filepath.IsAbs(candidate) {
		return "", false
	}
	for _, root := range []string{workspace, teamWorkspace} {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		rel, ok := relativizeAgainstRoot(candidate, root)
		if ok {
			return rel, true
		}
	}
	return "", false
}

func relativizeAgainstRoot(candidate, root string) (string, bool) {
	cleanCandidate := filepath.Clean(candidate)
	cleanRoot := filepath.Clean(root)
	if cleanCandidate == cleanRoot {
		return ".", true
	}
	if !strings.HasPrefix(cleanCandidate, cleanRoot+string(filepath.Separator)) {
		return "", false
	}
	rel, err := filepath.Rel(cleanRoot, cleanCandidate)
	if err != nil || rel == "" || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return rel, true
}
