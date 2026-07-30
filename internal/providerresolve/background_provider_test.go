package providerresolve

import (
	"context"
	"maps"
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

type stubSystemConfigStore struct {
	data map[string]string
}

func (s *stubSystemConfigStore) Get(context.Context, string) (string, error) { return "", nil }
func (s *stubSystemConfigStore) Set(context.Context, string, string) error   { return nil }
func (s *stubSystemConfigStore) Delete(context.Context, string) error        { return nil }
func (s *stubSystemConfigStore) List(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(s.data))
	maps.Copy(out, s.data)
	return out, nil
}

func TestResolveBackgroundProviderPrefersSharedSystemLLM(t *testing.T) {
	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registry.RegisterForTenant(tenantID, &stubProvider{name: "shared", model: "shared-default"})
	registry.RegisterForTenant(tenantID, &stubProvider{name: "legacy", model: "legacy-default"})

	provider, model := ResolveBackgroundProvider(
		context.Background(),
		tenantID,
		registry,
		&stubSystemConfigStore{data: map[string]string{
			SystemLLMProviderKey:  "shared",
			SystemLLMModelKey:     "shared-explicit",
			"background.provider": "legacy",
			"background.model":    "legacy-explicit",
		}},
	)

	if provider == nil {
		t.Fatal("expected provider, got nil")
	}
	if provider.Name() != "shared" {
		t.Fatalf("provider.Name() = %q, want %q", provider.Name(), "shared")
	}
	if model != "shared-explicit" {
		t.Fatalf("model = %q, want %q", model, "shared-explicit")
	}
}

func TestResolveBackgroundProviderFallsBackToLegacyBackground(t *testing.T) {
	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registry.RegisterForTenant(tenantID, &stubProvider{name: "legacy", model: "legacy-default"})

	provider, model := ResolveBackgroundProvider(
		context.Background(),
		tenantID,
		registry,
		&stubSystemConfigStore{data: map[string]string{
			"background.provider": "legacy",
		}},
	)

	if provider == nil {
		t.Fatal("expected provider, got nil")
	}
	if provider.Name() != "legacy" {
		t.Fatalf("provider.Name() = %q, want %q", provider.Name(), "legacy")
	}
	if model != "legacy-default" {
		t.Fatalf("model = %q, want %q", model, "legacy-default")
	}
}
