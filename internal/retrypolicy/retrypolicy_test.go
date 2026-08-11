package retrypolicy

import (
	"context"
	"errors"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

type stubSystemConfigStore struct {
	values map[string]string
}

func (s stubSystemConfigStore) Get(_ context.Context, key string) (string, error) {
	if v, ok := s.values[key]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func (s stubSystemConfigStore) Set(context.Context, string, string) error { return nil }
func (s stubSystemConfigStore) Delete(context.Context, string) error      { return nil }
func (s stubSystemConfigStore) List(context.Context) (map[string]string, error) {
	return s.values, nil
}

func TestWithDialogRetryUsesConfiguredValue(t *testing.T) {
	ctx := WithDialogRetry(context.Background(), stubSystemConfigStore{
		values: map[string]string{DialogRetryCountKey: "3"},
	}, "")

	if got, ok := providers.RetryCountFromContext(ctx); !ok || got != 3 {
		t.Fatalf("RetryCountFromContext() = (%d, %v), want (3, true)", got, ok)
	}
}

func TestWithBackgroundRetryFallsBackToDefault(t *testing.T) {
	ctx := WithBackgroundRetry(context.Background(), stubSystemConfigStore{}, "")

	if got, ok := providers.RetryCountFromContext(ctx); !ok || got != DefaultBackgroundRetryCount {
		t.Fatalf("RetryCountFromContext() = (%d, %v), want (%d, true)", got, ok, DefaultBackgroundRetryCount)
	}
}

func TestLoadRetryCountTreatsNegativeAsFallback(t *testing.T) {
	got := LoadDialogRetryCount(context.Background(), stubSystemConfigStore{
		values: map[string]string{DialogRetryCountKey: "-1"},
	})
	if got != DefaultDialogRetryCount {
		t.Fatalf("LoadDialogRetryCount() = %d, want %d", got, DefaultDialogRetryCount)
	}
}
