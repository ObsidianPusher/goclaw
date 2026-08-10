package agent

import (
	"context"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

type stubSystemConfigStore struct {
	values map[string]string
}

func (s stubSystemConfigStore) Get(context.Context, string) (string, error) { return "", nil }
func (s stubSystemConfigStore) Set(context.Context, string, string) error   { return nil }
func (s stubSystemConfigStore) Delete(context.Context, string) error        { return nil }
func (s stubSystemConfigStore) List(context.Context) (map[string]string, error) {
	return s.values, nil
}

func TestResolveGlobalContextSettings_PrefersSystemConfigsOverStaticDefaults(t *testing.T) {
	baseCompaction := &config.CompactionConfig{
		ReserveTokensFloor: 20000,
		MaxHistoryShare:    0.85,
		KeepLastMessages:   4,
	}
	basePruning := &config.ContextPruningConfig{
		Mode:               "off",
		KeepLastAssistants: 3,
	}

	compaction, pruning := resolveGlobalContextSettings(context.Background(), ResolverDeps{
		CompactionCfg:     baseCompaction,
		ContextPruningCfg: basePruning,
		SystemConfigs: stubSystemConfigStore{values: map[string]string{
			"agent.compaction.max_history_share":         "0.65",
			"agent.compaction.keep_last_messages":        "8",
			"agent.context_pruning.mode":                 "cache-ttl",
			"agent.context_pruning.keep_last_assistants": "6",
		}},
	})

	if compaction == nil {
		t.Fatal("compaction config should not be nil")
	}
	if got := compaction.MaxHistoryShare; got != 0.65 {
		t.Fatalf("max history share = %v, want 0.65", got)
	}
	if got := compaction.KeepLastMessages; got != 8 {
		t.Fatalf("keep last messages = %d, want 8", got)
	}
	if got := compaction.ReserveTokensFloor; got != 20000 {
		t.Fatalf("reserve tokens floor = %d, want 20000", got)
	}

	if pruning == nil {
		t.Fatal("pruning config should not be nil")
	}
	if got := pruning.Mode; got != "cache-ttl" {
		t.Fatalf("pruning mode = %q, want cache-ttl", got)
	}
	if got := pruning.KeepLastAssistants; got != 6 {
		t.Fatalf("keep last assistants = %d, want 6", got)
	}

	if baseCompaction.MaxHistoryShare != 0.85 {
		t.Fatalf("base compaction mutated: got %v, want 0.85", baseCompaction.MaxHistoryShare)
	}
	if basePruning.Mode != "off" {
		t.Fatalf("base pruning mutated: got %q, want off", basePruning.Mode)
	}
}
