package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/titanous/json5"
)

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		DataDir: "./data",
		Runtime: RuntimeConfig{
			LogLevel:      "info",
			MigrationsDir: "./migrations",
			MemoryLimitMB: 256,
		},
		Agents: AgentsConfig{
			Defaults: AgentDefaults{
				Workspace:           "./workspace",
				RestrictToWorkspace: true,
				Provider:            "anthropic",
				Model:               "claude-sonnet-4-5-20250929",
				MaxTokens:           DefaultMaxTokens,
				Temperature:         DefaultTemperature,
				MaxToolIterations:   DefaultMaxIterations,
				MaxToolCalls:        25,
				ContextWindow:       DefaultContextWindow,
				Subagents: &SubagentsConfig{
					MaxConcurrent: 20,
					MaxSpawnDepth: 1,
				},
			},
		},
		Channels: ChannelsConfig{
			Telegram: TelegramConfig{
				ReactionLevel: "full",
			},
		},
		Gateway: GatewayConfig{
			Host:            "0.0.0.0",
			Port:            18790,
			MaxMessageChars: DefaultMaxMessageChars,
			RateLimitRPM:    20,
			CertFile:        "/etc/ssl/certs/server.crt",
			KeyFile:         "/etc/ssl/private/server.key",
		},
		Database: DatabaseConfig{
			SQLitePath: "./data/goclaw.db",
		},
		Backup: BackupConfig{
			OutputDir: "./data/backups",
		},
		Tools: ToolsConfig{
			Browser: BrowserToolConfig{
				Enabled:  true,
				Headless: true,
			},
			ExecApproval: ExecApprovalCfg{
				Security: "full",
				Ask:      "off",
			},
			RateLimitPerHour: 150,
		},
		Packages: PackagesConfig{
			GitHub: GitHubPackagesConfig{
				BinDir:         "./data/.runtime/bin",
				ManifestPath:   "./data/.runtime/github-packages.json",
				MaxAssetSizeMB: 200,
			},
		},
		Sessions: SessionsConfig{},
		Skills: SkillsConfig{
			StorageDir: "./data/skills-store",
			GlobalDir:  "./data/skills",
			BuiltinDir: "./bundled-skills",
			RuntimeDir: "./data/.runtime",
		},
		Scheduler: SchedulerConfig{
			Lanes: defaultSchedulerLanes(),
		},
	}
}

func defaultSchedulerLanes() []SchedulerLaneConfig {
	return []SchedulerLaneConfig{
		{Name: "main", Concurrency: 30},
		{Name: "subagent", Concurrency: 50},
		{Name: "team", Concurrency: 100},
		{Name: "cron", Concurrency: 30},
	}
}

func randomHexToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// Load reads config from a JSON file and fills any missing defaults.
func Load(path string) (*Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg.ensureGeneratedDefaultsForCreate()
			if err := Save(path, cfg); err != nil {
				slog.Warn("create default config failed; returning in-memory defaults", "path", path, "error", err)
				return cfg, nil
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := json5.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	cfg.normalizeLoadedConfig()
	cfg.ensureGeneratedDefaultsForLoad()
	return cfg, nil
}

func (c *Config) normalizeLoadedConfig() {
	if c.Database.SQLitePath == "" {
		c.Database.SQLitePath = "./data/goclaw.db"
	}
	if c.Runtime.LogLevel == "" {
		c.Runtime.LogLevel = "info"
	}
	if c.Runtime.MigrationsDir == "" {
		c.Runtime.MigrationsDir = "./migrations"
	}
	if c.Runtime.MemoryLimitMB <= 0 {
		c.Runtime.MemoryLimitMB = 256
	}
	if len(c.Scheduler.Lanes) == 0 {
		c.Scheduler.Lanes = defaultSchedulerLanes()
	} else {
		for i := range c.Scheduler.Lanes {
			c.Scheduler.Lanes[i].Name = strings.TrimSpace(c.Scheduler.Lanes[i].Name)
			if c.Scheduler.Lanes[i].Concurrency <= 0 {
				c.Scheduler.Lanes[i].Concurrency = 2
			}
		}
	}
	if c.Gateway.Host == "" {
		c.Gateway.Host = "0.0.0.0"
	}
	if c.Gateway.Port == 0 {
		c.Gateway.Port = 18790
	}
	if c.Gateway.CertFile == "" {
		c.Gateway.CertFile = "/etc/ssl/certs/server.crt"
	}
	if c.Gateway.KeyFile == "" {
		c.Gateway.KeyFile = "/etc/ssl/private/server.key"
	}
	if c.DataDir == "" {
		c.DataDir = "./data"
	}
	if c.Agents.Defaults.Workspace == "" {
		c.Agents.Defaults.Workspace = "./workspace"
	}
	if c.Agents.Defaults.Provider == "" {
		c.Agents.Defaults.Provider = "anthropic"
	}
	if c.Agents.Defaults.Model == "" {
		c.Agents.Defaults.Model = "claude-sonnet-4-5-20250929"
	}
	if c.Skills.StorageDir == "" {
		c.Skills.StorageDir = "./data/skills-store"
	}
	if c.Skills.GlobalDir == "" {
		c.Skills.GlobalDir = "./data/skills"
	}
	if c.Skills.BuiltinDir == "" {
		c.Skills.BuiltinDir = "./bundled-skills"
	}
	if c.Skills.RuntimeDir == "" {
		c.Skills.RuntimeDir = "./data/.runtime"
	}
	if c.Packages.GitHub.BinDir == "" {
		c.Packages.GitHub.BinDir = "./data/.runtime/bin"
	}
	if c.Packages.GitHub.ManifestPath == "" {
		c.Packages.GitHub.ManifestPath = "./data/.runtime/github-packages.json"
	}
	if c.Packages.GitHub.MaxAssetSizeMB <= 0 {
		c.Packages.GitHub.MaxAssetSizeMB = 200
	}
	if c.Backup.OutputDir == "" {
		c.Backup.OutputDir = "./data/backups"
	}
	if c.Channels.Telegram.Token != "" {
		c.Channels.Telegram.Enabled = true
	}
	if c.Channels.Discord.Token != "" {
		c.Channels.Discord.Enabled = true
	}
	if c.Channels.Zalo.Token != "" {
		c.Channels.Zalo.Enabled = true
	}
	if c.Channels.Feishu.AppID != "" && c.Channels.Feishu.AppSecret != "" {
		c.Channels.Feishu.Enabled = true
	}
	if c.Channels.Slack.BotToken != "" && c.Channels.Slack.AppToken != "" {
		c.Channels.Slack.Enabled = true
	}
	if c.Tools.Browser.RemoteURL != "" {
		c.Tools.Browser.Enabled = true
	}
	c.Gateway.OwnerIDs = trimCleanStrings(c.Gateway.OwnerIDs)
	c.Gateway.AllowedOrigins = trimCleanStrings(c.Gateway.AllowedOrigins)
}

func (c *Config) ensureGeneratedDefaultsForCreate() {
	if c.Gateway.Token == "" {
		c.Gateway.Token = randomHexToken(16)
	}
	c.ensureGeneratedRuntimeDefaults()
}

func (c *Config) ensureGeneratedDefaultsForLoad() {
	c.ensureGeneratedRuntimeDefaults()
}

func (c *Config) ensureGeneratedRuntimeDefaults() {
	if c.Database.EncryptionKey == "" {
		c.Database.EncryptionKey = randomHexToken(32)
	}
}

func trimCleanStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Save writes the config to a JSON file.
func Save(path string, cfg *Config) error {
	cfg.mu.RLock()
	defer cfg.mu.RUnlock()

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

// SaveAtomic writes the config atomically using a two-phase commit:
// 1. Write to temp file
// 2. Verify temp file is valid
// 3. Create backup of original (if exists)
// 4. Atomic rename temp -> target
// If any step fails, previous state is preserved.
func SaveAtomic(path string, cfg *Config) error {
	cfg.mu.RLock()
	defer cfg.mu.RUnlock()

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	// Phase 1: Write to temp file
	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, data, 0600); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	defer func() {
		// Clean up temp file if it still exists (failed before rename)
		os.Remove(tempPath)
	}()

	// Phase 2: Verify temp file (paranoid check)
	if _, err := os.Stat(tempPath); err != nil {
		return fmt.Errorf("verify temp file: %w", err)
	}

	// Phase 3: Create backup if original exists
	if _, err := os.Stat(path); err == nil {
		backupPath := path + ".backup"
		// Copy original to backup (don't use rename - we want to keep original until rename succeeds)
		originalData, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read original for backup: %w", err)
		}
		if err := os.WriteFile(backupPath, originalData, 0600); err != nil {
			return fmt.Errorf("create backup: %w", err)
		}
	}

	// Phase 4: Atomic rename
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("atomic rename: %w", err)
	}

	return nil
}

// Hash returns a SHA-256 hash of the config for optimistic concurrency.
func (c *Config) Hash() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	data, _ := json.Marshal(c)
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h[:8])
}

// ResolvedDataDir returns the expanded data directory path.
func (c *Config) ResolvedDataDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.DataDir, "./data")
}

// WorkspacePath returns the expanded workspace path.
func (c *Config) WorkspacePath() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return NormalizeWorkspacePath(c.Agents.Defaults.Workspace)
}

// ResolvedRuntimeDir returns the resolved runtime directory.
func (c *Config) ResolvedRuntimeDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Skills.RuntimeDir, filepath.Join("./data", ".runtime"))
}

// ResolvedSkillsStorageDir returns the resolved skills store directory.
func (c *Config) ResolvedSkillsStorageDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Skills.StorageDir, filepath.Join("./data", "skills-store"))
}

// ResolvedGlobalSkillsDir returns the resolved user-managed skills directory.
func (c *Config) ResolvedGlobalSkillsDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Skills.GlobalDir, filepath.Join("./data", "skills"))
}

// ResolvedBuiltinSkillsDir returns the resolved bundled skills directory.
func (c *Config) ResolvedBuiltinSkillsDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Skills.BuiltinDir, "./bundled-skills")
}

// ResolvedBundledSkillsDir returns the resolved seed source for bundled skills.
func (c *Config) ResolvedBundledSkillsDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.Skills.BundledDir != "" {
		return resolveExecutablePath(c.Skills.BundledDir, "./bundled-skills")
	}
	return resolveExecutablePath(c.Skills.BuiltinDir, "./bundled-skills")
}

// ResolvedMigrationsDir returns the resolved migration directory.
func (c *Config) ResolvedMigrationsDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Runtime.MigrationsDir, "./migrations")
}

// ResolvedGitHubPackagesBinDir returns the resolved GitHub package install dir.
func (c *Config) ResolvedGitHubPackagesBinDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Packages.GitHub.BinDir, filepath.Join("./data", ".runtime", "bin"))
}

// ResolvedGitHubPackagesManifestPath returns the resolved manifest path.
func (c *Config) ResolvedGitHubPackagesManifestPath() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return resolveExecutablePath(c.Packages.GitHub.ManifestPath, filepath.Join("./data", ".runtime", "github-packages.json"))
}

// ResolvedSchedulerLaneConfigs returns the effective scheduler lane configuration.
func (c *Config) ResolvedSchedulerLaneConfigs() []SchedulerLaneConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.Scheduler.Lanes) == 0 {
		return defaultSchedulerLanes()
	}
	out := make([]SchedulerLaneConfig, 0, len(c.Scheduler.Lanes))
	for _, lane := range c.Scheduler.Lanes {
		if lane.Name == "" {
			continue
		}
		concurrency := lane.Concurrency
		if concurrency <= 0 {
			concurrency = 2
		}
		out = append(out, SchedulerLaneConfig{Name: lane.Name, Concurrency: concurrency})
	}
	if len(out) == 0 {
		return defaultSchedulerLanes()
	}
	return out
}

// ResolveAgent returns the effective config for a given agent ID,
// merging defaults with per-agent overrides.
func (c *Config) ResolveAgent(agentID string) AgentDefaults {
	c.mu.RLock()
	defer c.mu.RUnlock()

	d := c.Agents.Defaults
	if spec, ok := c.Agents.List[agentID]; ok {
		if spec.Provider != "" {
			d.Provider = spec.Provider
		}
		if spec.Model != "" {
			d.Model = spec.Model
		}
		if spec.MaxTokens > 0 {
			d.MaxTokens = spec.MaxTokens
		}
		if spec.Temperature > 0 {
			d.Temperature = spec.Temperature
		}
		if spec.MaxToolIterations > 0 {
			d.MaxToolIterations = spec.MaxToolIterations
		}
		if spec.ContextWindow > 0 {
			d.ContextWindow = spec.ContextWindow
		}
		if spec.MaxToolCalls > 0 {
			d.MaxToolCalls = spec.MaxToolCalls
		}
		if spec.Workspace != "" {
			d.Workspace = spec.Workspace
		}
		if spec.Sandbox != nil {
			d.Sandbox = spec.Sandbox
		}
		if spec.AgentType != "" {
			d.AgentType = spec.AgentType
		}
	}

	return d
}

// ResolveDefaultAgentID returns the ID of the agent marked as default,
// or "default" if none is explicitly marked.
func (c *Config) ResolveDefaultAgentID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	for id, spec := range c.Agents.List {
		if spec.Default {
			return id
		}
	}
	return DefaultAgentID
}

// ResolveDisplayName returns the display name for an agent.
// Falls back to "GoClaw" if not configured.
func (c *Config) ResolveDisplayName(agentID string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if spec, ok := c.Agents.List[agentID]; ok && spec.DisplayName != "" {
		return spec.DisplayName
	}
	return "GoClaw"
}

// ApplyEnvOverrides is retained for compatibility; env overrides were removed.
func (c *Config) ApplyEnvOverrides() {}

func resolveExecutablePath(path, fallback string) string {
	if path == "" {
		path = fallback
	}
	path = ExpandHome(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	exe, err := os.Executable()
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(exe), path))
}

func defaultWorkspacePath() string {
	return resolveExecutablePath("./workspace", "./workspace")
}

// ExpandHome replaces leading ~ with the user home directory.
func ExpandHome(path string) string {
	if path == "" || path[0] != '~' {
		return path
	}
	home, _ := os.UserHomeDir()
	if len(path) > 1 && path[1] == '/' {
		return home + path[1:]
	}
	return home
}

// ContractHome replaces the user home directory prefix with ~.
// Reverse of ExpandHome — used to store portable paths in the database.
func ContractHome(path string) string {
	return contractHome(path, userHomeDir())
}

func contractHome(path, home string) string {
	if path == "" {
		return path
	}
	home = filepath.Clean(home)
	if home == "" || home == string(filepath.Separator) {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}

func userHomeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// normalizeConfiguredWorkspacePath expands and validates the configured
// workspace path. Invalid paths fall back to the default workspace so the
// runtime never operates from cwd or filesystem root by accident.
// NormalizeWorkspacePath expands and validates a workspace path.
// Invalid paths fall back to the default workspace so the runtime never
// operates from cwd or filesystem root by accident.
func NormalizeWorkspacePath(path string) string {
	expanded := ExpandHome(path)
	if expanded == "" {
		return defaultWorkspacePath()
	}
	clean := filepath.Clean(expanded)
	if !filepath.IsAbs(clean) || isFilesystemRoot(clean) {
		slog.Warn("invalid workspace path configured; falling back to default",
			"configured", path, "expanded", expanded, "fallback", "./workspace")
		return defaultWorkspacePath()
	}
	return clean
}

func isFilesystemRoot(path string) bool {
	clean := filepath.Clean(path)
	if clean == string(filepath.Separator) {
		return true
	}
	vol := filepath.VolumeName(clean)
	if vol != "" {
		root := vol + string(filepath.Separator)
		return clean == root
	}
	return false
}
