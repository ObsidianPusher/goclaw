package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestRegisterProvidersFromDB_DashScopeUsesChatCompletionsWireFormat(t *testing.T) {
	t.Parallel()

	var requestBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("request path = %q, want /chat/completions", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer upstream.Close()

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	providerStore := providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "dashscope",
		ProviderType: store.ProviderDashScope,
		APIBase:      upstream.URL,
		APIKey:       "test-key",
		Enabled:      true,
	}}}

	registerProvidersFromDB(registry, providerStore, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	provider, err := registry.GetForTenant(tenantID, "dashscope")
	if err != nil {
		t.Fatalf("registry.GetForTenant(dashscope): %v", err)
	}
	if _, ok := provider.(*providers.DashScopeProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.DashScopeProvider", provider)
	}

	_, err = provider.Chat(context.Background(), providers.ChatRequest{Messages: []providers.Message{
		{Role: "user", Content: "find weather"},
		{Role: "assistant", ToolCalls: []providers.ToolCall{{ID: "call_1", Name: "weather", Arguments: map[string]any{"city": "Shanghai"}}}},
		{Role: "tool", ToolCallID: "call_1", Content: `{"temperature":25}`},
		{Role: "user", Content: "continue"},
	}})
	if err != nil {
		t.Fatalf("provider.Chat: %v", err)
	}

	if _, hasInput := requestBody["input"]; hasInput {
		t.Fatalf("DashScope must not receive Responses input: %#v", requestBody)
	}
	messages, ok := requestBody["messages"].([]any)
	if !ok {
		t.Fatalf("messages = %T, want []any", requestBody["messages"])
	}
	assistant, ok := messages[1].(map[string]any)
	if !ok {
		t.Fatalf("assistant message = %T, want map", messages[1])
	}
	if content, exists := assistant["content"]; !exists || content != nil {
		t.Fatalf("assistant tool-call content = %#v (exists=%v), want explicit null", content, exists)
	}
	if _, ok := assistant["tool_calls"]; !ok {
		t.Fatalf("assistant tool-call message missing tool_calls: %#v", assistant)
	}
}

func TestRegisterProvidersFromDB_MiniMaxUsesItsChatCompletionsEndpoint(t *testing.T) {
	t.Parallel()

	var requestBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/text/chatcompletion_v2" {
			t.Errorf("request path = %q, want /text/chatcompletion_v2", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer upstream.Close()

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	providerStore := providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "minimax",
		ProviderType: store.ProviderMiniMax,
		APIBase:      upstream.URL,
		APIKey:       "test-key",
		Enabled:      true,
	}}}

	registerProvidersFromDB(registry, providerStore, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	provider, err := registry.GetForTenant(tenantID, "minimax")
	if err != nil {
		t.Fatalf("registry.GetForTenant(minimax): %v", err)
	}
	if _, ok := provider.(*providers.OpenAIProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.OpenAIProvider", provider)
	}

	_, err = provider.Chat(context.Background(), providers.ChatRequest{Messages: []providers.Message{{Role: "user", Content: "hello"}}})
	if err != nil {
		t.Fatalf("provider.Chat: %v", err)
	}
	if _, hasInput := requestBody["input"]; hasInput {
		t.Fatalf("MiniMax must not receive Responses input: %#v", requestBody)
	}
	if _, ok := requestBody["messages"].([]any); !ok {
		t.Fatalf("messages = %T, want []any", requestBody["messages"])
	}
}

func TestRegisterProvidersFromDB_PreservesProviderSpecificDefaultModels(t *testing.T) {
	t.Parallel()

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registerProvidersFromDB(registry, providerStoreStub{providers: []store.LLMProviderData{
		{
			TenantID: tenantID, Name: "bailian", ProviderType: store.ProviderBailian,
			APIBase: "https://example.test/v1", APIKey: "test-key", Enabled: true,
		},
		{
			TenantID: tenantID, Name: "novita", ProviderType: store.ProviderNovita,
			APIBase: "https://example.test/v1", APIKey: "test-key", Enabled: true,
		},
	}}, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	for _, tc := range []struct {
		name      string
		wantModel string
	}{
		{name: "bailian", wantModel: "qwen3.5-plus"},
		{name: "novita", wantModel: store.NovitaDefaultModel},
	} {
		provider, err := registry.GetForTenant(tenantID, tc.name)
		if err != nil {
			t.Fatalf("registry.GetForTenant(%s): %v", tc.name, err)
		}
		if got := provider.DefaultModel(); got != tc.wantModel {
			t.Errorf("%s default model = %q, want %q", tc.name, got, tc.wantModel)
		}
	}
}

func TestRegisterProvidersFromDB_GenericCompatibleTypesUseChatCompletionsWireFormat(t *testing.T) {
	t.Parallel()

	var requestBodies []map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("request path = %q, want /chat/completions", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		requestBodies = append(requestBodies, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer upstream.Close()

	tenantID := uuid.New()
	providerTypes := []string{
		store.ProviderGeminiNative,
		store.ProviderOpenRouter,
		store.ProviderGroq,
		store.ProviderMistral,
		store.ProviderXAI,
		store.ProviderCohere,
		store.ProviderPerplexity,
		store.ProviderBailian,
		store.ProviderYesScale,
		store.ProviderZai,
		store.ProviderZaiCoding,
		store.ProviderOllamaCloud,
		store.ProviderNovita,
		store.ProviderBytePlus,
		store.ProviderBytePlusCoding,
	}
	rows := make([]store.LLMProviderData, 0, len(providerTypes))
	for _, providerType := range providerTypes {
		rows = append(rows, store.LLMProviderData{
			TenantID:     tenantID,
			Name:         providerType,
			ProviderType: providerType,
			APIBase:      upstream.URL,
			APIKey:       "test-key",
			Enabled:      true,
		})
	}
	registry := providers.NewRegistry(nil)
	registerProvidersFromDB(registry, providerStoreStub{providers: rows}, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	for _, providerType := range providerTypes {
		provider, err := registry.GetForTenant(tenantID, providerType)
		if err != nil {
			t.Fatalf("registry.GetForTenant(%s): %v", providerType, err)
		}
		if _, ok := provider.(*providers.OpenAIProvider); !ok {
			t.Fatalf("registered provider %s = %T, want *providers.OpenAIProvider", providerType, provider)
		}
		if _, err := provider.Chat(context.Background(), providers.ChatRequest{Messages: []providers.Message{{Role: "user", Content: "hello"}}}); err != nil {
			t.Fatalf("%s provider.Chat: %v", providerType, err)
		}
	}

	if len(requestBodies) != len(providerTypes) {
		t.Fatalf("request count = %d, want %d", len(requestBodies), len(providerTypes))
	}
	for i, body := range requestBodies {
		if _, hasInput := body["input"]; hasInput {
			t.Fatalf("%s must not receive Responses input: %#v", providerTypes[i], body)
		}
		if _, ok := body["messages"].([]any); !ok {
			t.Fatalf("%s messages = %T, want []any", providerTypes[i], body["messages"])
		}
	}
}

func TestRegisterProvidersFromDB_RegistersACPProviderWithoutChangingProtocol(t *testing.T) {
	t.Parallel()

	binary := filepath.Join(t.TempDir(), "acp-agent")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatalf("write ACP test binary: %v", err)
	}

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registerProvidersFromDB(registry, providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "acp-agent",
		ProviderType: store.ProviderACP,
		APIBase:      binary,
		Enabled:      true,
	}}}, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	provider, err := registry.GetForTenant(tenantID, "acp-agent")
	if err != nil {
		t.Fatalf("registry.GetForTenant(acp-agent): %v", err)
	}
	if _, ok := provider.(*providers.ACPProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.ACPProvider", provider)
	}
	if closer, ok := provider.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
}

func TestRegisterProvidersFromDB_RegistersClaudeCLIProviderWithoutChangingProtocol(t *testing.T) {
	t.Parallel()

	binary := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatalf("write Claude CLI test binary: %v", err)
	}

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registerProvidersFromDB(registry, providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "claude-cli",
		ProviderType: store.ProviderClaudeCLI,
		APIBase:      binary,
		Enabled:      true,
	}}}, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	provider, err := registry.GetForTenant(tenantID, "claude-cli")
	if err != nil {
		t.Fatalf("registry.GetForTenant(claude-cli): %v", err)
	}
	if _, ok := provider.(*providers.ClaudeCLIProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.ClaudeCLIProvider", provider)
	}
}

func TestRegisterProvidersFromDB_RegistersOllamaWithChatCompletionsWireFormat(t *testing.T) {
	t.Parallel()

	var requestBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer upstream.Close()

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registerProvidersFromDB(registry, providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "ollama",
		ProviderType: store.ProviderOllama,
		APIBase:      upstream.URL + "/v1",
		Enabled:      true,
	}}}, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	provider, err := registry.GetForTenant(tenantID, "ollama")
	if err != nil {
		t.Fatalf("registry.GetForTenant(ollama): %v", err)
	}
	if _, ok := provider.(*providers.OpenAIProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.OpenAIProvider", provider)
	}
	if _, err := provider.Chat(context.Background(), providers.ChatRequest{Messages: []providers.Message{{Role: "user", Content: "hello"}}}); err != nil {
		t.Fatalf("provider.Chat: %v", err)
	}
	if _, hasInput := requestBody["input"]; hasInput {
		t.Fatalf("Ollama must not receive Responses input: %#v", requestBody)
	}
	if _, ok := requestBody["messages"].([]any); !ok {
		t.Fatalf("messages = %T, want []any", requestBody["messages"])
	}
}

func TestRegisterProvidersFromDB_RegistersChatGPTOAuthAsCodexProvider(t *testing.T) {
	t.Parallel()

	tenantID := uuid.New()
	registry := providers.NewRegistry(nil)
	registerProvidersFromDB(registry, providerStoreStub{providers: []store.LLMProviderData{{
		TenantID:     tenantID,
		Name:         "chatgpt-oauth",
		ProviderType: store.ProviderChatGPTOAuth,
		APIBase:      "https://chatgpt.com/backend-api",
		Enabled:      true,
	}}}, nil, "", "", nil, config.Default(), providers.NewInMemoryRegistry())

	provider, err := registry.GetForTenant(tenantID, "chatgpt-oauth")
	if err != nil {
		t.Fatalf("registry.GetForTenant(chatgpt-oauth): %v", err)
	}
	if _, ok := provider.(*providers.CodexProvider); !ok {
		t.Fatalf("registered provider = %T, want *providers.CodexProvider", provider)
	}
}
