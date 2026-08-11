package retrypolicy

import (
	"context"
	"strconv"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

const (
	DialogRetryCountKey     = "request.dialog_retry_count"
	BackgroundRetryCountKey = "request.background_retry_count"

	DefaultDialogRetryCount     = 5
	DefaultBackgroundRetryCount = 5
)

func WithDialogRetry(ctx context.Context, sc store.SystemConfigStore, tenantID string) context.Context {
	return withRetryKey(ctx, sc, tenantID, DialogRetryCountKey, DefaultDialogRetryCount)
}

func WithBackgroundRetry(ctx context.Context, sc store.SystemConfigStore, tenantID string) context.Context {
	return withRetryKey(ctx, sc, tenantID, BackgroundRetryCountKey, DefaultBackgroundRetryCount)
}

func LoadDialogRetryCount(ctx context.Context, sc store.SystemConfigStore) int {
	return loadRetryCount(ctx, sc, DialogRetryCountKey, DefaultDialogRetryCount)
}

func LoadBackgroundRetryCount(ctx context.Context, sc store.SystemConfigStore) int {
	return loadRetryCount(ctx, sc, BackgroundRetryCountKey, DefaultBackgroundRetryCount)
}

func withRetryKey(ctx context.Context, sc store.SystemConfigStore, tenantID string, key string, fallback int) context.Context {
	if tenantID != "" {
		if tid, err := uuid.Parse(tenantID); err == nil {
			ctx = store.WithTenantID(ctx, tid)
		}
	}
	return providers.WithRetryCount(ctx, loadRetryCount(ctx, sc, key, fallback))
}

func loadRetryCount(ctx context.Context, sc store.SystemConfigStore, key string, fallback int) int {
	if fallback < 0 {
		fallback = 0
	}
	if sc == nil {
		return fallback
	}
	raw, err := sc.Get(ctx, key)
	if err != nil || raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}
