package cmd

import (
	"log/slog"
	"runtime/debug"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

const defaultRuntimeMemoryLimitMB = 256

func effectiveRuntimeMemoryLimitMB(cfg *config.Config) int {
	if cfg != nil && cfg.Runtime.MemoryLimitMB > 0 {
		return cfg.Runtime.MemoryLimitMB
	}
	return defaultRuntimeMemoryLimitMB
}

func applyRuntimeMemoryLimit(cfg *config.Config) {
	limitMB := effectiveRuntimeMemoryLimitMB(cfg)
	limitBytes := int64(limitMB) * 1024 * 1024
	debug.SetMemoryLimit(limitBytes)
	slog.Info("runtime memory limit applied", "memory_limit_mb", limitMB)
}
