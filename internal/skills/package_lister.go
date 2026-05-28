package skills

import (
	"context"
	"time"
)

// PackageInfo describes a single installed package.
type PackageInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// GitHubPackageListEntry is a viewer-safe projection of GitHubPackageEntry.
// Deliberately omits AssetURL / SHA256 / AssetName so viewer-level callers of
// GET /v1/packages don't receive CDN download URLs or checksum metadata —
// those are install-time details the UI never renders. Mirrors the same
// narrowing applied to the release-picker endpoint (`assetPreview`).
type GitHubPackageListEntry struct {
	Name        string    `json:"name"`
	Repo        string    `json:"repo"`
	Tag         string    `json:"tag"`
	Binaries    []string  `json:"binaries"`
	InstalledAt time.Time `json:"installed_at"`
}

// InstalledPackages groups installed packages by manager.
// System is retained for backward compatibility but is no longer populated.
type InstalledPackages struct {
	System []PackageInfo            `json:"system"`
	GitHub []GitHubPackageListEntry `json:"github,omitempty"`
}

const listTimeout = 15 * time.Second

// ListInstalledPackages returns installed GitHub packages.
// System packages are no longer managed by GoClaw and remain empty.
func ListInstalledPackages(ctx context.Context, _ any) *InstalledPackages {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	result := &InstalledPackages{}
	if gh := DefaultGitHubInstaller(); gh != nil {
		if entries, err := gh.List(); err == nil {
			result.GitHub = make([]GitHubPackageListEntry, 0, len(entries))
			for _, e := range entries {
				result.GitHub = append(result.GitHub, GitHubPackageListEntry{
					Name:        e.Name,
					Repo:        e.Repo,
					Tag:         e.Tag,
					Binaries:    e.Binaries,
					InstalledAt: e.InstalledAt,
				})
			}
		}
	}
	return result
}
