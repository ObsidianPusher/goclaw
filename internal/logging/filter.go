package logging

import (
	"context"
	"log/slog"
)

// NoWarnHandler wraps a slog.Handler and suppresses warn-level records.
type NoWarnHandler struct {
	inner slog.Handler
}

// SuppressWarn returns a handler that drops warn-level records while preserving
// info/error output and any inner handler configuration.
func SuppressWarn(inner slog.Handler) slog.Handler {
	if inner == nil {
		return nil
	}
	return &NoWarnHandler{inner: inner}
}

func (h *NoWarnHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if level == slog.LevelWarn {
		return false
	}
	return h.inner.Enabled(ctx, level)
}

func (h *NoWarnHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		return nil
	}
	return h.inner.Handle(ctx, r)
}

func (h *NoWarnHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &NoWarnHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *NoWarnHandler) WithGroup(name string) slog.Handler {
	return &NoWarnHandler{inner: h.inner.WithGroup(name)}
}
