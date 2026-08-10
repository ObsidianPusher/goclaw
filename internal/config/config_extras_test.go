package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- NormalizeAgentID ---

func TestNormalizeAgentID(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"default", "default"},
		{"my-agent", "my-agent"},
		{"MY_AGENT", "my_agent"},
		{"Hello World", "hello-world"},
		{"agent@123", "agent-123"},
		{"  trimmed  ", "trimmed"},
		{"", "default"},
		{"   ", "default"},
		// leading dashes stripped (falls through best-effort path)
		{"---leading", "leading"},
		// trailing dashes stripped via best-effort path (already valid regex allows trailing dashes
		// only when input passes validIDRe; raw "trailing---" DOES match so it's returned as-is)
		{"trailing---", "trailing---"},
		// special chars become dashes, then trailing dash stripped
		{"agent!@#$%", "agent"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := NormalizeAgentID(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeAgentID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestNormalizeAgentID_Long(t *testing.T) {
	long := strings.Repeat("a", 100)
	got := NormalizeAgentID(long)
	if len(got) > 64 {
		t.Errorf("NormalizeAgentID truncation failed: len=%d", len(got))
	}
}

// --- ExpandHome / ContractHome ---

func TestExpandHome(t *testing.T) {
	home, _ := os.UserHomeDir()

	got := ExpandHome("~/foo/bar")
	if !strings.HasPrefix(got, home) {
		t.Errorf("ExpandHome(~/foo/bar) = %q, expected to start with %q", got, home)
	}

	// Non-tilde path is unchanged
	abs := "/absolute/path"
	if ExpandHome(abs) != abs {
		t.Errorf("ExpandHome(%q) should be unchanged", abs)
	}

	// Empty string
	if ExpandHome("") != "" {
		t.Error("ExpandHome('') should return ''")
	}
}

func TestContractHome(t *testing.T) {
	home, _ := os.UserHomeDir()

	contracted := ContractHome(filepath.Join(home, "projects", "goclaw"))
	if !strings.HasPrefix(contracted, "~") {
		t.Errorf("ContractHome should start with ~, got %q", contracted)
	}

	// Non-home path is unchanged
	abs := "/some/other/path"
	if ContractHome(abs) != abs {
		t.Errorf("ContractHome(%q) should be unchanged", abs)
	}

	// Empty
	if ContractHome("") != "" {
		t.Error("ContractHome('') should return ''")
	}
}

func TestContractHome_RootHomeDoesNotCorruptAbsolutePaths(t *testing.T) {
	got := contractHome("/mnt/media_rw/runtime/workspace", "/")
	if got != "/mnt/media_rw/runtime/workspace" {
		t.Fatalf("contractHome with root home should not rewrite path, got %q", got)
	}
}

func TestNormalizeConfiguredWorkspacePath(t *testing.T) {
	got := NormalizeWorkspacePath("~mnt/dm-1/.ugreen_nas/830402/data/openclaw/runtime/workspace")
	if !filepath.IsAbs(got) {
		t.Fatalf("expected normalized workspace to be absolute, got %q", got)
	}
	if strings.Contains(got, "~mnt") {
		t.Fatalf("expected invalid tilde path to be normalized away, got %q", got)
	}

	defaultWS := NormalizeWorkspacePath(".")
	if !filepath.IsAbs(defaultWS) {
		t.Fatalf("expected fallback workspace to be absolute, got %q", defaultWS)
	}
	if defaultWS == "." || defaultWS == string(filepath.Separator) {
		t.Fatalf("expected fallback workspace to avoid cwd/root, got %q", defaultWS)
	}

	rootWS := NormalizeWorkspacePath(string(filepath.Separator))
	if rootWS == string(filepath.Separator) {
		t.Fatalf("expected filesystem root to be rejected, got %q", rootWS)
	}
}

// --- ResolveAgent ---

func TestResolveAgent_Default(t *testing.T) {
	cfg := Default()
	d := cfg.ResolveAgent("nonexistent")

	if d.Provider != "anthropic" {
		t.Errorf("expected default provider, got %q", d.Provider)
	}
	if d.MaxTokens != DefaultMaxTokens {
		t.Errorf("expected default max tokens, got %d", d.MaxTokens)
	}
}

func TestResolveAgent_Override(t *testing.T) {
	cfg := Default()
	cfg.Agents.List = map[string]AgentSpec{
		"myagent": {
			Provider:  "openai",
			Model:     "gpt-4o",
			MaxTokens: 4096,
			AgentType: "predefined",
		},
	}

	d := cfg.ResolveAgent("myagent")
	if d.Provider != "openai" {
		t.Errorf("expected openai, got %q", d.Provider)
	}
	if d.Model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %q", d.Model)
	}
	if d.MaxTokens != 4096 {
		t.Errorf("expected 4096, got %d", d.MaxTokens)
	}
	if d.AgentType != "predefined" {
		t.Errorf("expected predefined, got %q", d.AgentType)
	}
	// Temperature should still be from defaults (not overridden)
	if d.Temperature != DefaultTemperature {
		t.Errorf("unset Temperature should inherit default, got %v", d.Temperature)
	}
}

// --- ResolveDefaultAgentID ---

func TestResolveDefaultAgentID_NoDefault(t *testing.T) {
	cfg := Default()
	got := cfg.ResolveDefaultAgentID()
	if got != DefaultAgentID {
		t.Errorf("expected %q, got %q", DefaultAgentID, got)
	}
}

func TestResolveDefaultAgentID_Explicit(t *testing.T) {
	cfg := Default()
	cfg.Agents.List = map[string]AgentSpec{
		"agent-a": {Default: false},
		"agent-b": {Default: true},
	}
	got := cfg.ResolveDefaultAgentID()
	if got != "agent-b" {
		t.Errorf("expected agent-b, got %q", got)
	}
}

// --- ResolveDisplayName ---

func TestResolveDisplayName_Default(t *testing.T) {
	cfg := Default()
	got := cfg.ResolveDisplayName("nonexistent")
	if got != "GoClaw" {
		t.Errorf("expected GoClaw fallback, got %q", got)
	}
}

func TestResolveDisplayName_Set(t *testing.T) {
	cfg := Default()
	cfg.Agents.List = map[string]AgentSpec{
		"myagent": {DisplayName: "My Custom Agent"},
	}
	got := cfg.ResolveDisplayName("myagent")
	if got != "My Custom Agent" {
		t.Errorf("expected 'My Custom Agent', got %q", got)
	}
}

// --- Hash ---

func TestConfigHash(t *testing.T) {
	cfg1 := Default()
	cfg2 := Default()

	h1 := cfg1.Hash()
	h2 := cfg2.Hash()

	if h1 != h2 {
		t.Errorf("identical configs should have same hash: %q vs %q", h1, h2)
	}

	// Changing a field should change the hash
	cfg2.Gateway.Port = 9999
	h3 := cfg2.Hash()
	if h1 == h3 {
		t.Error("modified config should have different hash")
	}
}

// --- ReplaceFrom ---

func TestReplaceFrom(t *testing.T) {
	dst := Default()
	src := Default()
	src.Gateway.Port = 12345
	src.DataDir = "/custom/data"

	dst.ReplaceFrom(src)

	if dst.Gateway.Port != 12345 {
		t.Errorf("ReplaceFrom should copy port, got %d", dst.Gateway.Port)
	}
	if dst.DataDir != "/custom/data" {
		t.Errorf("ReplaceFrom should copy DataDir, got %q", dst.DataDir)
	}
}

// --- CronConfig helpers ---

func TestCronConfig_JobTimeoutDuration_Default(t *testing.T) {
	cc := CronConfig{}
	got := cc.JobTimeoutDuration()
	if got != DefaultJobTimeout {
		t.Errorf("expected default timeout %v, got %v", DefaultJobTimeout, got)
	}
}

func TestCronConfig_JobTimeoutDuration_Custom(t *testing.T) {
	cc := CronConfig{JobTimeout: "5m"}
	got := cc.JobTimeoutDuration()
	if got != 5*time.Minute {
		t.Errorf("expected 5m, got %v", got)
	}
}

func TestCronConfig_JobTimeoutDuration_Invalid(t *testing.T) {
	cc := CronConfig{JobTimeout: "not-a-duration"}
	got := cc.JobTimeoutDuration()
	if got != DefaultJobTimeout {
		t.Errorf("invalid duration should fall back to default, got %v", got)
	}
}

func TestCronConfig_ToRetryConfig_Defaults(t *testing.T) {
	cc := CronConfig{}
	got := cc.ToRetryConfig()
	// Should apply cron default retry config
	if got.MaxRetries <= 0 {
		t.Errorf("default MaxRetries should be positive, got %d", got.MaxRetries)
	}
}

func TestCronConfig_ToRetryConfig_Custom(t *testing.T) {
	cc := CronConfig{
		MaxRetries:     5,
		RetryBaseDelay: "1s",
		RetryMaxDelay:  "60s",
	}
	got := cc.ToRetryConfig()
	if got.MaxRetries != 5 {
		t.Errorf("expected MaxRetries=5, got %d", got.MaxRetries)
	}
	if got.BaseDelay != time.Second {
		t.Errorf("expected BaseDelay=1s, got %v", got.BaseDelay)
	}
	if got.MaxDelay != 60*time.Second {
		t.Errorf("expected MaxDelay=60s, got %v", got.MaxDelay)
	}
}

// --- ApplySystemConfigs ---

func TestApplySystemConfigs(t *testing.T) {
	cfg := Default()
	cfg.ApplySystemConfigs(map[string]string{
		"agent.default_provider":    "openai",
		"agent.default_model":       "gpt-4o",
		"agent.context_window":      "100000",
		"gateway.rate_limit_rpm":    "60",
		"gateway.max_message_chars": "50000",
		"runtime.memory_limit_mb":   "256",
	})

	if cfg.Agents.Defaults.Provider != "openai" {
		t.Errorf("provider: got %q", cfg.Agents.Defaults.Provider)
	}
	if cfg.Agents.Defaults.Model != "gpt-4o" {
		t.Errorf("model: got %q", cfg.Agents.Defaults.Model)
	}
	if cfg.Agents.Defaults.ContextWindow != 100000 {
		t.Errorf("context_window: got %d", cfg.Agents.Defaults.ContextWindow)
	}
	if cfg.Gateway.RateLimitRPM != 60 {
		t.Errorf("rate_limit_rpm: got %d", cfg.Gateway.RateLimitRPM)
	}
	if cfg.Runtime.MemoryLimitMB != 256 {
		t.Errorf("runtime.memory_limit_mb: got %d", cfg.Runtime.MemoryLimitMB)
	}
}

func TestApplySystemConfigs_SharedLLMOverridesLegacyFeatureProviders(t *testing.T) {
	cfg := Default()
	cfg.ApplySystemConfigs(map[string]string{
		"llm.provider":         "openai",
		"llm.model":            "gpt-4.1",
		"background.provider":  "anthropic",
		"background.model":     "claude-sonnet-4",
		"compaction.threshold": "120",
		"compaction.provider":  "groq",
		"compaction.model":     "llama-legacy",
	})

	if cfg.Gateway.BackgroundProvider != "openai" {
		t.Fatalf("background provider = %q, want %q", cfg.Gateway.BackgroundProvider, "openai")
	}
	if cfg.Gateway.BackgroundModel != "gpt-4.1" {
		t.Fatalf("background model = %q, want %q", cfg.Gateway.BackgroundModel, "gpt-4.1")
	}
	if cfg.Channels.PendingCompaction == nil {
		t.Fatal("pending compaction config should be initialized")
	}
	if cfg.Channels.PendingCompaction.Provider != "openai" {
		t.Fatalf("compaction provider = %q, want %q", cfg.Channels.PendingCompaction.Provider, "openai")
	}
	if cfg.Channels.PendingCompaction.Model != "gpt-4.1" {
		t.Fatalf("compaction model = %q, want %q", cfg.Channels.PendingCompaction.Model, "gpt-4.1")
	}
	if cfg.Channels.PendingCompaction.Threshold != 120 {
		t.Fatalf("compaction threshold = %d, want %d", cfg.Channels.PendingCompaction.Threshold, 120)
	}
}

func TestApplySystemConfigs_AgentContextCompactionAndPruning(t *testing.T) {
	cfg := Default()
	cfg.ApplySystemConfigs(map[string]string{
		"agent.compaction.reserve_tokens_floor":               "18000",
		"agent.compaction.max_history_share":                  "0.72",
		"agent.compaction.keep_last_messages":                 "6",
		"agent.compaction.memory_flush_enabled":               "false",
		"agent.compaction.memory_flush_soft_threshold_tokens": "2500",
		"agent.context_pruning.mode":                          "cache-ttl",
		"agent.context_pruning.ttl":                           "7m",
		"agent.context_pruning.keep_last_assistants":          "5",
		"agent.context_pruning.soft_trim_ratio":               "0.35",
		"agent.context_pruning.hard_clear_ratio":              "0.55",
		"agent.context_pruning.min_prunable_tool_chars":       "64000",
		"agent.context_pruning.soft_trim_max_chars":           "5000",
		"agent.context_pruning.soft_trim_head_chars":          "1700",
		"agent.context_pruning.soft_trim_tail_chars":          "1600",
		"agent.context_pruning.hard_clear_enabled":            "false",
		"agent.context_pruning.hard_clear_placeholder":        "[trimmed]",
	})

	if cfg.Agents.Defaults.Compaction == nil {
		t.Fatal("agent compaction config should be initialized")
	}
	if got := cfg.Agents.Defaults.Compaction.ReserveTokensFloor; got != 18000 {
		t.Fatalf("reserve tokens floor = %d, want 18000", got)
	}
	if got := cfg.Agents.Defaults.Compaction.MaxHistoryShare; got != 0.72 {
		t.Fatalf("max history share = %v, want 0.72", got)
	}
	if got := cfg.Agents.Defaults.Compaction.KeepLastMessages; got != 6 {
		t.Fatalf("keep last messages = %d, want 6", got)
	}
	if cfg.Agents.Defaults.Compaction.MemoryFlush == nil {
		t.Fatal("memory flush config should be initialized")
	}
	if got := cfg.Agents.Defaults.Compaction.MemoryFlush.Enabled; got == nil || *got {
		t.Fatalf("memory flush enabled = %v, want false", got)
	}
	if got := cfg.Agents.Defaults.Compaction.MemoryFlush.SoftThresholdTokens; got != 2500 {
		t.Fatalf("memory flush soft threshold = %d, want 2500", got)
	}

	if cfg.Agents.Defaults.ContextPruning == nil {
		t.Fatal("agent context pruning config should be initialized")
	}
	if got := cfg.Agents.Defaults.ContextPruning.Mode; got != "cache-ttl" {
		t.Fatalf("pruning mode = %q, want cache-ttl", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.TTL; got != "7m" {
		t.Fatalf("pruning ttl = %q, want 7m", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.KeepLastAssistants; got != 5 {
		t.Fatalf("keep last assistants = %d, want 5", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.SoftTrimRatio; got != 0.35 {
		t.Fatalf("soft trim ratio = %v, want 0.35", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.HardClearRatio; got != 0.55 {
		t.Fatalf("hard clear ratio = %v, want 0.55", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.MinPrunableToolChars; got != 64000 {
		t.Fatalf("min prunable tool chars = %d, want 64000", got)
	}
	if cfg.Agents.Defaults.ContextPruning.SoftTrim == nil {
		t.Fatal("soft trim config should be initialized")
	}
	if got := cfg.Agents.Defaults.ContextPruning.SoftTrim.MaxChars; got != 5000 {
		t.Fatalf("soft trim max chars = %d, want 5000", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.SoftTrim.HeadChars; got != 1700 {
		t.Fatalf("soft trim head chars = %d, want 1700", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.SoftTrim.TailChars; got != 1600 {
		t.Fatalf("soft trim tail chars = %d, want 1600", got)
	}
	if cfg.Agents.Defaults.ContextPruning.HardClear == nil {
		t.Fatal("hard clear config should be initialized")
	}
	if got := cfg.Agents.Defaults.ContextPruning.HardClear.Enabled; got == nil || *got {
		t.Fatalf("hard clear enabled = %v, want false", got)
	}
	if got := cfg.Agents.Defaults.ContextPruning.HardClear.Placeholder; got != "[trimmed]" {
		t.Fatalf("hard clear placeholder = %q, want [trimmed]", got)
	}
}

// --- Save / Load round-trip ---

func TestSaveLoad_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg := Default()
	cfg.Gateway.Port = 7654
	cfg.DataDir = "/test/data"

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	if loaded.Gateway.Port != 7654 {
		t.Errorf("port round-trip: got %d", loaded.Gateway.Port)
	}
	if loaded.DataDir != "/test/data" {
		t.Errorf("DataDir round-trip: got %q", loaded.DataDir)
	}
}

// --- File values should remain stable when config is explicit ---

func TestLoad_FileValuesPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.json5")
	os.WriteFile(path, []byte(`{"agents":{"defaults":{"provider":"anthropic","model":"claude-3-5"}}}`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if cfg.Agents.Defaults.Provider != "anthropic" {
		t.Errorf("file provider should be preserved: got %q", cfg.Agents.Defaults.Provider)
	}
}

// --- Data dir from file ---

func TestLoad_DataDirFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"data_dir":"./custom-data"}`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if cfg.DataDir != "./custom-data" {
		t.Errorf("data dir not applied from file: got %q", cfg.DataDir)
	}
}

// --- Telemetry from file ---

func TestLoad_TelemetryFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"telemetry":{"enabled":true,"endpoint":"localhost:4317","protocol":"grpc"}}`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if !cfg.Telemetry.Enabled {
		t.Error("telemetry.enabled should enable telemetry")
	}
	if cfg.Telemetry.Endpoint != "localhost:4317" {
		t.Errorf("telemetry endpoint: got %q", cfg.Telemetry.Endpoint)
	}
}

// --- Sandbox from file ---

func TestLoad_SandboxFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"agents":{"defaults":{"sandbox":{"mode":"all","image":"my-sandbox:latest","memory_mb":1024}}}}`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if cfg.Agents.Defaults.Sandbox == nil {
		t.Fatal("sandbox config should not be nil after file value")
	}
	if cfg.Agents.Defaults.Sandbox.Mode != "all" {
		t.Errorf("sandbox mode: got %q", cfg.Agents.Defaults.Sandbox.Mode)
	}
	if cfg.Agents.Defaults.Sandbox.Image != "my-sandbox:latest" {
		t.Errorf("sandbox image: got %q", cfg.Agents.Defaults.Sandbox.Image)
	}
	if cfg.Agents.Defaults.Sandbox.MemoryMB != 1024 {
		t.Errorf("sandbox memory: got %d", cfg.Agents.Defaults.Sandbox.MemoryMB)
	}
}

// --- SandboxConfig.ToSandboxConfig ---

func TestSandboxConfig_ToSandboxConfig_Nil(t *testing.T) {
	var sc *SandboxConfig
	got := sc.ToSandboxConfig()
	// Should return defaults without panic
	if got.TimeoutSec <= 0 {
		t.Errorf("expected positive timeout, got %d", got.TimeoutSec)
	}
}

func TestSandboxConfig_ToSandboxConfig_AllModes(t *testing.T) {
	tests := []struct {
		input string
	}{
		{"all"},
		{"non-main"},
		{"off"},
		{"unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			sc := &SandboxConfig{Mode: tt.input, Image: "test:latest", MemoryMB: 256, CPUs: 2.0}
			got := sc.ToSandboxConfig()
			if tt.input == "all" || tt.input == "non-main" {
				// just ensure no panic
				_ = got
			}
			if got.Image != "test:latest" {
				t.Errorf("image not propagated: got %q", got.Image)
			}
			if got.MemoryMB != 256 {
				t.Errorf("memory not propagated: got %d", got.MemoryMB)
			}
			if got.CPUs != 2.0 {
				t.Errorf("cpus not propagated: got %v", got.CPUs)
			}
		})
	}
}

// --- Channel auto-enable ---

func TestLoad_ChannelAutoEnable_Telegram(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"channels":{"telegram":{"token":"bot123:abc"}}}`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if !cfg.Channels.Telegram.Enabled {
		t.Error("Telegram should be auto-enabled when token is set")
	}
	if cfg.Channels.Telegram.Token != "bot123:abc" {
		t.Errorf("telegram token: got %q", cfg.Channels.Telegram.Token)
	}
}

func TestLoad_ChannelAutoEnable_Slack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"channels":{"slack":{"bot_token":"xoxb-bot","app_token":"xapp-app"}}}`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if !cfg.Channels.Slack.Enabled {
		t.Error("Slack should be auto-enabled when both tokens are set")
	}
}
