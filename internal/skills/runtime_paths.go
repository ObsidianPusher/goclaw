package skills

import (
	"context"
	"path/filepath"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

// runtimeDirFromExecutable resolves the writable runtime directory used by
// plugin packages and executable shims. It is always relative to the running
// binary so standalone linux-musl artifacts remain self-contained.
func runtimeDirFromExecutable() string {
	return filepath.Clean(filepath.Join(config.ExecutableDir(), "data", ".runtime"))
}

// runtimeCoreDirFromExecutable resolves the bundled runtime root directory.
// Core runtimes are kept separate from user-installed packages so startup
// self-heal can refresh the runtime payload without touching package data.
func runtimeCoreDirFromExecutable() string {
	return filepath.Join(runtimeDirFromExecutable(), "core")
}

// runtimeBinaryCandidates returns the ordered set of executable paths to try
// for a runtime binary. The runtime/bin directory is authoritative.
func runtimeBinaryCandidates(name string) []string {
	runtimeDir := runtimeDirFromExecutable()
	if runtimeDir == "" {
		return nil
	}
	base := []string{
		filepath.Join(runtimeDir, "bin", name),
		filepath.Join(runtimeCoreDirFromExecutable(), "python", "bin", name),
	}
	if runtime.GOOS == "windows" {
		exts := []string{".exe", ".cmd", ".bat"}
		out := make([]string, 0, len(base)*(len(exts)+1))
		for _, candidate := range base {
			out = append(out, candidate)
			for _, ext := range exts {
				out = append(out, candidate+ext)
			}
		}
		return out
	}
	return base
}

// resolveSystemBinary finds a binary using the process PATH first, then falls
// back to a login shell lookup. The shell fallback covers GUI/service launches
// where the process PATH is narrower than the user's shell PATH.
func resolveSystemBinary(name string) (string, bool) {
	if path, err := exec.LookPath(name); err == nil {
		return path, true
	}
	if runtime.GOOS == "windows" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sh", "-lc", "command -v "+name).CombinedOutput()
	if err != nil {
		return "", false
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", false
	}
	return path, true
}
