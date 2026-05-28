package skills

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

// RuntimeInfo describes a single runtime binary's availability and version.
type RuntimeInfo struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
}

// RuntimeStatus holds the availability of all prerequisite runtimes.
type RuntimeStatus struct {
	Runtimes []RuntimeInfo `json:"runtimes"`
	Ready    bool          `json:"ready"` // true if all critical runtimes are available
}

// CheckRuntimes probes the system for prerequisite binaries and returns their status.
func CheckRuntimes() *RuntimeStatus {
	checks := []struct {
		name     string
		bin      string
		vFlag    string
		critical bool // if missing, Ready=false
	}{
		{"python3", "python3", "--version", true},
	}

	status := &RuntimeStatus{Ready: true}

	for _, c := range checks {
		info := RuntimeInfo{Name: c.name}

		binPath, ok := findRuntimeBinary(c.bin)
		if !ok {
			info.Available = false
			if c.critical {
				status.Ready = false
			}
		} else {
			info.Available = true
			if c.vFlag != "" {
				info.Version = getVersion(binPath, c.vFlag)
			}
		}

		status.Runtimes = append(status.Runtimes, info)
	}

	// Check github-bin runtime directory (where GitHub-installed binaries live).
	ghInfo := RuntimeInfo{Name: "github-bin"}
	binDir := filepath.Join(runtimeDirFromExecutable(), "bin")
	if gh := DefaultGitHubInstaller(); gh != nil && gh.Config != nil && gh.Config.BinDir != "" {
		binDir = gh.Config.BinDir
		if !filepath.IsAbs(binDir) {
			binDir = filepath.Join(config.ExecutableDir(), binDir)
		}
	}
	if fi, err := os.Stat(binDir); err == nil && fi.IsDir() {
		ghInfo.Available = true
		if gh := DefaultGitHubInstaller(); gh != nil {
			if entries, err := gh.List(); err == nil {
				switch len(entries) {
				case 0:
					ghInfo.Version = "0 packages installed"
				case 1:
					ghInfo.Version = fmt.Sprintf("%s@%s", entries[0].Repo, entries[0].Tag)
				default:
					ghInfo.Version = fmt.Sprintf("%d packages installed", len(entries))
				}
			}
		}
	}
	status.Runtimes = append(status.Runtimes, ghInfo)

	return status
}

// getVersion runs "bin flag" with a timeout and returns the first line of output.
func getVersion(bin, flag string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, bin, flag).CombinedOutput()
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(out))
	if idx := strings.IndexByte(s, '\n'); idx > 0 {
		s = s[:idx]
	}
	// Strip path info from outputs like "python 3.x from /usr/lib/...".
	if idx := strings.Index(s, " from "); idx > 0 {
		s = s[:idx]
	}
	return s
}

func findRuntimeBinary(name string) (string, bool) {
	for _, candidate := range runtimeBinaryCandidates(name) {
		if candidate == name {
			if path, ok := resolveSystemBinary(candidate); ok {
				return path, true
			}
			continue
		}
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate, true
		}
	}
	if path, ok := resolveSystemBinary(name); ok {
		return path, true
	}
	return "", false
}
