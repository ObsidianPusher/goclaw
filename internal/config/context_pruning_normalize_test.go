package config

import (
	"encoding/json"
	"testing"
)

func TestNormalizeContextPruningJSON_NullishInputsBecomeNil(t *testing.T) {
	t.Parallel()
	cases := []json.RawMessage{
		nil,
		json.RawMessage(""),
		json.RawMessage("null"),
		json.RawMessage("{}"),
	}
	for _, input := range cases {
		if got := NormalizeContextPruningJSON(input); got != nil {
			t.Fatalf("NormalizeContextPruningJSON(%q) = %s, want nil", string(input), string(got))
		}
	}
}

func TestNormalizeContextPruningJSON_LegacyObjectGetsCacheTTLMode(t *testing.T) {
	t.Parallel()
	got := NormalizeContextPruningJSON(json.RawMessage(`{"keepLastAssistants":4,"ttl":"10m"}`))
	if got == nil {
		t.Fatal("NormalizeContextPruningJSON returned nil")
	}
	var cfg ContextPruningConfig
	if err := json.Unmarshal(got, &cfg); err != nil {
		t.Fatalf("unmarshal normalized config: %v", err)
	}
	if cfg.Mode != "cache-ttl" {
		t.Fatalf("mode = %q, want cache-ttl", cfg.Mode)
	}
	if cfg.KeepLastAssistants != 4 {
		t.Fatalf("keepLastAssistants = %d, want 4", cfg.KeepLastAssistants)
	}
	if cfg.TTL != "10m" {
		t.Fatalf("ttl = %q, want 10m", cfg.TTL)
	}
}

func TestParseContextPruningJSON_ExplicitOffPreserved(t *testing.T) {
	t.Parallel()
	cfg := ParseContextPruningJSON(json.RawMessage(`{"mode":"off","ttl":"5m"}`))
	if cfg == nil {
		t.Fatal("ParseContextPruningJSON returned nil")
	}
	if cfg.Mode != "off" {
		t.Fatalf("mode = %q, want off", cfg.Mode)
	}
	if cfg.TTL != "5m" {
		t.Fatalf("ttl = %q, want 5m", cfg.TTL)
	}
}
