package config

import "testing"

func TestApplyDBSecrets_FillsBlankValues(t *testing.T) {
	cfg := Default()
	cfg.Gateway.Token = ""
	cfg.Tts.OpenAI.APIKey = ""

	cfg.ApplyDBSecrets(map[string]string{
		"gateway.token":      "db-gateway-token",
		"tts.openai.api_key": "db-openai-key",
	})

	if cfg.Gateway.Token != "db-gateway-token" {
		t.Fatalf("gateway token = %q, want db value", cfg.Gateway.Token)
	}
	if cfg.Tts.OpenAI.APIKey != "db-openai-key" {
		t.Fatalf("openai api key = %q, want db value", cfg.Tts.OpenAI.APIKey)
	}
}

func TestApplyDBSecrets_DoesNotOverrideExplicitConfigValues(t *testing.T) {
	cfg := Default()
	cfg.Gateway.Token = "file-gateway-token"
	cfg.Tts.OpenAI.APIKey = "file-openai-key"

	cfg.ApplyDBSecrets(map[string]string{
		"gateway.token":      "db-gateway-token",
		"tts.openai.api_key": "db-openai-key",
	})

	if cfg.Gateway.Token != "file-gateway-token" {
		t.Fatalf("gateway token = %q, want explicit file value", cfg.Gateway.Token)
	}
	if cfg.Tts.OpenAI.APIKey != "file-openai-key" {
		t.Fatalf("openai api key = %q, want explicit file value", cfg.Tts.OpenAI.APIKey)
	}
}
