package cmd

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/edition"
	"github.com/nextlevelbuilder/goclaw/internal/gateway"
	"github.com/nextlevelbuilder/goclaw/internal/logging"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
)

type gatewayBootstrap struct {
	cfg       *config.Config
	cfgPath   string
	logTee    *gateway.LogTee
	modelReg  providers.ModelRegistry
	providers *providers.Registry
	workspace string
	dataDir   string
}

func bootstrapGateway(cfgPath string, verbose bool) (*gatewayBootstrap, error) {
	logLevel := slog.LevelInfo
	if verbose {
		logLevel = slog.LevelDebug
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}

	switch strings.ToLower(cfg.Runtime.LogLevel) {
	case "debug":
		logLevel = slog.LevelDebug
	case "info":
		logLevel = slog.LevelInfo
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	default:
		if cfg.Runtime.LogLevel != "" {
			slog.Info("unknown log_level ignored, using info", "value", cfg.Runtime.LogLevel)
		}
	}

	textHandler := logging.SuppressWarn(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))
	logTee := gateway.NewLogTee(textHandler)
	slog.SetDefault(slog.New(logTee))
	applyRuntimeMemoryLimit(cfg)

	switch strings.ToLower(cfg.Runtime.Edition) {
	case "lite":
		edition.SetCurrent(edition.Lite)
		slog.Info("edition: lite (config)")
	case "standard":
		edition.SetCurrent(edition.Standard)
		slog.Info("edition: standard (config)")
	case "":
	default:
		slog.Warn("unknown runtime.edition, using default", "value", cfg.Runtime.Edition)
	}

	workspace := config.ExpandHome(cfg.Agents.Defaults.Workspace)
	if !filepath.IsAbs(workspace) {
		workspace, _ = filepath.Abs(workspace)
	}
	if err := os.MkdirAll(workspace, 0755); err != nil {
		return nil, err
	}

	if !edition.Current().IsLimited() {
		tools.DetectServerIPs(context.Background())
	}

	dataDir := cfg.ResolvedDataDir()
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "goclaw")
	}

	modelReg := providers.NewInMemoryRegistry()
	modelReg.RegisterResolver("anthropic", &providers.AnthropicForwardCompat{})
	modelReg.RegisterResolver("openai", &providers.OpenAIForwardCompat{})

	providerRegistry := providers.NewRegistry(store.TenantIDFromContext)
	registerProviders(providerRegistry, cfg, modelReg)

	return &gatewayBootstrap{
		cfg:       cfg,
		cfgPath:   cfgPath,
		logTee:    logTee,
		modelReg:  modelReg,
		providers: providerRegistry,
		workspace: workspace,
		dataDir:   dataDir,
	}, nil
}
