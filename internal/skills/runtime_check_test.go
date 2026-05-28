package skills

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckRuntimes_GitHubBinUsesManifestSummary(t *testing.T) {
	binDir := t.TempDir()
	manifestPath := filepath.Join(t.TempDir(), "github-packages.json")

	if err := os.WriteFile(manifestPath, []byte(`{
  "version": 1,
  "packages": [
    {
      "name": "gh",
      "repo": "cli/cli",
      "tag": "v2.45.0",
      "binaries": ["gh"],
      "sha256": "deadbeef",
      "asset_url": "https://example.invalid/gh.tar.gz",
      "asset_name": "gh.tar.gz",
      "asset_size_bytes": 1234,
      "installed_at": "`+time.Now().UTC().Format(time.RFC3339)+`"
    }
  ]
}`), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	old := DefaultGitHubInstaller()
	t.Cleanup(func() { SetDefaultGitHubInstaller(old) })

	SetDefaultGitHubInstaller(NewGitHubInstaller(nil, &GitHubPackagesConfig{
		BinDir:       binDir,
		ManifestPath: manifestPath,
	}))

	status := CheckRuntimes()
	var gh RuntimeInfo
	for _, rt := range status.Runtimes {
		if rt.Name == "github-bin" {
			gh = rt
			break
		}
	}

	if !gh.Available {
		t.Fatalf("expected github-bin to be available")
	}
	if gh.Version != "cli/cli@v2.45.0" {
		t.Fatalf("unexpected github-bin summary: got %q", gh.Version)
	}
}
