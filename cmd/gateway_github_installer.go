package cmd

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/skills"
)

// initGitHubInstaller constructs the process-wide GitHub Releases installer
// from config.json and registers it via skills.SetDefaultGitHubInstaller.
func initGitHubInstaller(cfg *config.Config) {
	if cfg == nil {
		cfg = config.Default()
	}
	githubCfg := &skills.GitHubPackagesConfig{
		Token:          cfg.Packages.GitHub.Token,
		BinDir:         cfg.ResolvedGitHubPackagesBinDir(),
		ManifestPath:   cfg.ResolvedGitHubPackagesManifestPath(),
		AllowedOrgs:    cfg.Packages.GitHub.AllowedOrgs,
		MaxAssetSizeMB: cfg.Packages.GitHub.MaxAssetSizeMB,
	}

	// NewGitHubInstaller calls cfg.Defaults() — no need to invoke it here.
	client := skills.NewGitHubClient(githubCfg.Token)
	installer := skills.NewGitHubInstaller(client, githubCfg)
	skills.SetDefaultGitHubInstaller(installer)

	// Best-effort ensure bin dir + manifest dir exist.
	if err := os.MkdirAll(githubCfg.BinDir, 0o755); err != nil {
		slog.Warn("github.installer: mkdir bin dir failed", "path", githubCfg.BinDir, "error", err)
	}
	if err := os.MkdirAll(filepath.Dir(githubCfg.ManifestPath), 0o755); err != nil {
		slog.Warn("github.installer: mkdir manifest dir failed", "path", githubCfg.ManifestPath, "error", err)
	}

	slog.Info("packages: github installer enabled",
		"bin_dir", githubCfg.BinDir,
		"manifest", githubCfg.ManifestPath,
		"allowed_orgs", githubCfg.AllowedOrgs,
		"max_asset_mb", githubCfg.MaxAssetSizeMB,
		"token_set", githubCfg.Token != "",
	)
}
