package cmd

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type providerStoreStub struct {
	providers []store.LLMProviderData
}

func (s providerStoreStub) CreateProvider(context.Context, *store.LLMProviderData) error { return nil }
func (s providerStoreStub) GetProvider(context.Context, uuid.UUID) (*store.LLMProviderData, error) {
	return nil, nil
}
func (s providerStoreStub) GetProviderByName(context.Context, string) (*store.LLMProviderData, error) {
	return nil, nil
}
func (s providerStoreStub) ListProviders(context.Context) ([]store.LLMProviderData, error) {
	return nil, nil
}
func (s providerStoreStub) ListAllProviders(context.Context) ([]store.LLMProviderData, error) {
	return s.providers, nil
}
func (s providerStoreStub) UpdateProvider(context.Context, uuid.UUID, map[string]any) error {
	return nil
}
func (s providerStoreStub) DeleteProvider(context.Context, uuid.UUID) error { return nil }

func TestRegisterProvidersFromDB_RegistersDeepSeekProvider(t *testing.T) {
	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	providerStore := providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "deepseek",
		ProviderType: store.ProviderDeepSeek,
		APIBase:      "https://api.deepseek.com/v1",
		APIKey:       "test-key",
		Enabled:      true,
	}}}

	registerProvidersFromDB(registry, providerStore, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	got, err := registry.GetForTenant(tenantID, "deepseek")
	if err != nil {
		t.Fatalf("registry.GetForTenant(deepseek): %v", err)
	}
	if _, ok := got.(*providers.DeepSeekProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.DeepSeekProvider", got)
	}
}
