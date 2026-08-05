package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestProvidersHandlerListProviderModelsOpenAICompatAnnotatesKnownModels(t *testing.T) {
	token := setupProvidersAdminToken(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{
				{"id": "gpt-5.1-codex-max"},
				{"id": "gpt-5.4-experimental"},
			},
		})
	}))
	t.Cleanup(upstream.Close)

	providerStore := newMockProviderStore()
	provider := &store.LLMProviderData{
		BaseModel:    store.BaseModel{ID: uuid.New()},
		Name:         "openai",
		ProviderType: store.ProviderOpenAICompat,
		APIBase:      upstream.URL,
		APIKey:       "token",
		Enabled:      true,
	}
	if err := providerStore.CreateProvider(t.Context(), provider); err != nil {
		t.Fatalf("CreateProvider() error = %v", err)
	}

	handler := NewProvidersHandler(providerStore, newMockSecretsStore(), nil, "")
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/v1/providers/"+provider.ID.String()+"/models", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
	}

	var result ProviderModelsResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if len(result.Models) != 2 {
		t.Fatalf("models len = %d, want 2", len(result.Models))
	}
	if result.Models[0].Reasoning == nil {
		t.Fatal("known GPT-5.1 Codex Max reasoning = nil, want capability metadata")
	}
	if result.Models[0].Reasoning.DefaultEffort != "none" {
		t.Fatalf("known model default_effort = %q, want none", result.Models[0].Reasoning.DefaultEffort)
	}
	if result.Models[1].Reasoning != nil {
		t.Fatalf("unknown GPT-5 variant reasoning = %#v, want nil", result.Models[1].Reasoning)
	}
	if result.ReasoningDefaults != nil {
		t.Fatalf("reasoning_defaults = %#v, want nil when provider has no saved defaults", result.ReasoningDefaults)
	}
}

func TestProvidersHandlerListProviderModelsUsesStaticCatalogs(t *testing.T) {
	token := setupProvidersAdminToken(t)
	cases := []struct {
		name          string
		providerType  string
		apiBase       string
		wantModelIDs  []string
		wantStatus    int
		wantBaseMatch string
	}{
		{
			name:         "claude cli",
			providerType: store.ProviderClaudeCLI,
			apiBase:      "claude",
			wantModelIDs: []string{"sonnet", "opus", "haiku"},
		},
		{
			name:         "chatgpt oauth",
			providerType: store.ProviderChatGPTOAuth,
			apiBase:      "https://chatgpt.com/backend-api",
			wantModelIDs: []string{"gpt-5.4", "gpt-5.1"},
		},
		{
			name:         "acp",
			providerType: store.ProviderACP,
			apiBase:      "claude",
			wantModelIDs: []string{"claude", "codex", "gemini"},
		},
		{
			name:         "dashscope",
			providerType: store.ProviderDashScope,
			apiBase:      "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
			wantModelIDs: []string{"qwen3.6-plus", "wan2.6-video"},
		},
		{
			name:         "bailian",
			providerType: store.ProviderBailian,
			apiBase:      "https://coding-intl.dashscope.aliyuncs.com/v1",
			wantModelIDs: []string{"qwen3.6-plus", "glm-4.7"},
		},
		{
			name:         "minimax",
			providerType: store.ProviderMiniMax,
			apiBase:      "https://api.minimax.io/v1",
			wantModelIDs: []string{"MiniMax-Text-01", "speech-02-turbo"},
		},
		{
			name:         "gemini native",
			providerType: store.ProviderGeminiNative,
			apiBase:      "https://generativelanguage.googleapis.com/v1beta",
			wantModelIDs: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			providerStore := newMockProviderStore()
			provider := &store.LLMProviderData{
				BaseModel:    store.BaseModel{ID: uuid.New()},
				Name:         strings.ReplaceAll(tc.name, " ", "-"),
				ProviderType: tc.providerType,
				APIBase:      tc.apiBase,
				APIKey:       "token",
				Enabled:      true,
			}
			if err := providerStore.CreateProvider(t.Context(), provider); err != nil {
				t.Fatalf("CreateProvider() error = %v", err)
			}

			handler := NewProvidersHandler(providerStore, newMockSecretsStore(), nil, "")
			mux := http.NewServeMux()
			handler.RegisterRoutes(mux)

			req := httptest.NewRequest(http.MethodGet, "/v1/providers/"+provider.ID.String()+"/models", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status code = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
			}

			var result ProviderModelsResponse
			if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
				t.Fatalf("Decode() error = %v", err)
			}
			if len(tc.wantModelIDs) > 0 && len(result.Models) == 0 {
				t.Fatalf("models = %#v, want non-empty", result.Models)
			}
			for _, wantID := range tc.wantModelIDs {
				found := false
				for _, model := range result.Models {
					if model.ID == wantID {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("models missing %q in %#v", wantID, result.Models)
				}
			}
		})
	}
}

func TestProvidersHandlerListProviderModelsUsesOllamaNativeEndpoint(t *testing.T) {
	token := setupProvidersAdminToken(t)
	var requestedPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]any{
				{
					"name": "llama3.3",
					"details": map[string]any{
						"family":             "llama",
						"parameter_size":     "8B",
						"quantization_level": "Q4_K_M",
					},
				},
			},
		})
	}))
	t.Cleanup(upstream.Close)

	providerStore := newMockProviderStore()
	provider := &store.LLMProviderData{
		BaseModel:    store.BaseModel{ID: uuid.New()},
		Name:         "ollama",
		ProviderType: store.ProviderOllama,
		APIBase:      upstream.URL + "/v1",
		Enabled:      true,
	}
	if err := providerStore.CreateProvider(t.Context(), provider); err != nil {
		t.Fatalf("CreateProvider() error = %v", err)
	}

	handler := NewProvidersHandler(providerStore, newMockSecretsStore(), nil, "")
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/v1/providers/"+provider.ID.String()+"/models", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d, body=%s", w.Code, http.StatusOK, w.Body.String())
	}
	if requestedPath != "/api/tags" {
		t.Fatalf("requested path = %q, want /api/tags", requestedPath)
	}

	var result ProviderModelsResponse
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if len(result.Models) != 1 {
		t.Fatalf("models len = %d, want 1", len(result.Models))
	}
	if got, want := result.Models[0].Name, "llama 8B Q4_K_M"; got != want {
		t.Fatalf("model name = %q, want %q", got, want)
	}
}

func TestOpenAIModelsEndpoint(t *testing.T) {
	tests := []struct {
		base string
		want string
	}{
		{"https://api.openai.com", "https://api.openai.com/v1/models"},
		{"https://api.openai.com/v1", "https://api.openai.com/v1/models"},
		{"https://api.api2cn.com", "https://api.api2cn.com/v1/models"},
		{"https://api.api2cn.com/v1/responses", "https://api.api2cn.com/v1/models"},
		{"https://api.api2cn.com/responses", "https://api.api2cn.com/models"},
		{"https://api.api2cn.com/v1/chat/completions", "https://api.api2cn.com/v1/models"},
		{"https://api.api2cn.com/models", "https://api.api2cn.com/models"},
	}

	for _, tc := range tests {
		t.Run(tc.base, func(t *testing.T) {
			if got := openAIModelsEndpoint(tc.base); got != tc.want {
				t.Fatalf("openAIModelsEndpoint(%q) = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
}
