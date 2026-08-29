package cmd

import (
	"context"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

type systemConfigStoreStub struct {
	values map[string]string
}

func (s *systemConfigStoreStub) Get(_ context.Context, key string) (string, error) {
	return s.values[key], nil
}

func (s *systemConfigStoreStub) Set(_ context.Context, key, value string) error {
	s.values[key] = value
	return nil
}

func (s *systemConfigStoreStub) Delete(_ context.Context, key string) error {
	delete(s.values, key)
	return nil
}

func (s *systemConfigStoreStub) List(_ context.Context) (map[string]string, error) {
	return s.values, nil
}

func TestSeedSystemConfigs_IgnoresConfigFileValues(t *testing.T) {
	stored := &systemConfigStoreStub{values: map[string]string{}}
	fileConfig := config.Default()
	fileConfig.Agents.Defaults.Provider = "from-config-file"

	seedSystemConfigs(stored, nil, fileConfig)

	if got := stored.values["agent.default_provider"]; got != "anthropic" {
		t.Fatalf("seeded provider = %q, want built-in default %q", got, "anthropic")
	}
}
