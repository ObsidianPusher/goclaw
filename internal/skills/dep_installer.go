package skills

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// InstallTimeout is the wall-clock cap applied to a single package install.
// Exported so HTTP handlers that bypass InstallSingleDep (e.g. the github:
// fast path) can wrap their context with the same deadline.
const InstallTimeout = 5 * time.Minute

// InstallResult holds per-category install outcomes.
type InstallResult struct {
	GitHub []string `json:"github,omitempty"`
	Errors []string `json:"errors,omitempty"`
}

// AggregateMissingDeps scans all provided skill directories, merges their manifests,
// then checks which dependencies are missing.
// skillDirs is map[slug]->dir.
func AggregateMissingDeps(skillDirs map[string]string) (*SkillManifest, []string) {
	var merged *SkillManifest
	for _, dir := range skillDirs {
		m := ScanSkillDeps(dir)
		if m != nil {
			merged = MergeDeps(merged, m)
		}
	}
	if merged == nil || merged.IsEmpty() {
		return nil, nil
	}
	_, missing := CheckSkillDeps(merged)
	return merged, missing
}

// InstallSingleDep installs one dependency (format: "github:owner/repo[@tag]").
// Returns (ok, errorMessage). Logs progress via slog so the Log page can show install status.
func InstallSingleDep(ctx context.Context, dep string) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, InstallTimeout)
	defer cancel()

	slog.Info("skills: installing dep", "dep", dep)

	switch {
	case strings.HasPrefix(dep, "github:"):
		gh := DefaultGitHubInstaller()
		if gh == nil {
			return false, "github installer not configured"
		}
		if _, err := gh.Install(ctx, dep); err != nil {
			slog.Error("skills: github install failed", "dep", dep, "error", err)
			return false, err.Error()
		}
		slog.Info("skills: dep installed", "dep", dep)
		return true, ""
	default:
		return false, "only github: packages are supported; other package managers are disabled"
	}
}

// InstallDeps installs missing packages by category.
func InstallDeps(ctx context.Context, manifest *SkillManifest, missing []string) (*InstallResult, error) {
	ctx, cancel := context.WithTimeout(ctx, InstallTimeout)
	defer cancel()

	_ = manifest
	_ = ctx
	result := &InstallResult{}

	for _, dep := range missing {
		switch {
		case strings.HasPrefix(dep, "github:"):
			result.Errors = append(result.Errors, "github package installation is disabled in skill dependency auto-install")
		default:
			result.Errors = append(result.Errors, fmt.Sprintf("unsupported dependency in runtime: %s", dep))
		}
	}
	return result, nil
}

// UninstallPackage removes one package (format: "github:owner/repo[@tag]").
// Returns (ok, errorMessage).
func UninstallPackage(ctx context.Context, dep string) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, InstallTimeout)
	defer cancel()

	slog.Info("skills: uninstalling package", "dep", dep)

	switch {
	case strings.HasPrefix(dep, "github:"):
		gh := DefaultGitHubInstaller()
		if gh == nil {
			return false, "github installer not configured"
		}
		// Accept either "github:name" (manifest name only) or the full
		// "github:owner/repo[@tag]". For the full form we look up the manifest
		// entry by owner/repo so packages whose binary name differs from the
		// repo name (e.g. cli/cli → gh) can still be uninstalled via spec.
		name := strings.TrimPrefix(dep, "github:")
		if spec, err := ParseGitHubSpec(dep); err == nil {
			name = spec.Repo
			if entries, lerr := gh.List(); lerr == nil {
				want := spec.Owner + "/" + spec.Repo
				for _, e := range entries {
					if strings.EqualFold(e.Repo, want) {
						name = e.Name
						break
					}
				}
			}
		} else if slash := strings.Index(name, "/"); slash >= 0 {
			// Tolerate bare "owner/repo" without the scheme prefix.
			name = name[slash+1:]
			if at := strings.IndexByte(name, '@'); at >= 0 {
				name = name[:at]
			}
		}
		if err := gh.Uninstall(ctx, name); err != nil {
			slog.Error("skills: github uninstall failed", "dep", dep, "error", err)
			return false, err.Error()
		}
		slog.Info("skills: package uninstalled", "dep", dep)
		return true, ""
	default:
		return false, "only github: packages are supported; other package managers are disabled"
	}
}

// cleanCaches is retained for compatibility but intentionally does nothing.
func cleanCaches(ctx context.Context) { _ = ctx }
