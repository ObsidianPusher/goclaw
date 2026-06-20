package main

import (
	"context"
	"log/slog"
)

type warnFilterHandler struct {
	inner slog.Handler
}

func suppressWarns(inner slog.Handler) slog.Handler {
	if inner == nil {
		return nil
	}
	return &warnFilterHandler{inner: inner}
}

func (h *warnFilterHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if level == slog.LevelWarn {
		return false
	}
	return h.inner.Enabled(ctx, level)
}

func (h *warnFilterHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		return nil
	}
	return h.inner.Handle(ctx, r)
}

func (h *warnFilterHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &warnFilterHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *warnFilterHandler) WithGroup(name string) slog.Handler {
	return &warnFilterHandler{inner: h.inner.WithGroup(name)}
}
