package cmd

import (
	"log/slog"
	"runtime/debug"
	"sync/atomic"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

const defaultRuntimeMemoryLimitMB = 256

var runtimeMemoryLimitLastLogged atomic.Int64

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
	if shouldLogRuntimeMemoryLimit(limitMB) {
		slog.Info("runtime memory limit applied", "memory_limit_mb", limitMB)
	}
}

func shouldLogRuntimeMemoryLimit(limitMB int) bool {
	next := int64(limitMB)
	for {
		prev := runtimeMemoryLimitLastLogged.Load()
		if prev == next {
			return false
		}
		if runtimeMemoryLimitLastLogged.CompareAndSwap(prev, next) {
			return true
		}
	}
}
