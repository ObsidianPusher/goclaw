package cmd

import (
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/scheduler"
)

func toSchedulerLaneConfigs(src []config.SchedulerLaneConfig) []scheduler.LaneConfig {
	if len(src) == 0 {
		return scheduler.DefaultLanes()
	}
	out := make([]scheduler.LaneConfig, 0, len(src))
	for _, lane := range src {
		if lane.Name == "" {
			continue
		}
		concurrency := lane.Concurrency
		if concurrency <= 0 {
			concurrency = 2
		}
		out = append(out, scheduler.LaneConfig{Name: lane.Name, Concurrency: concurrency})
	}
	if len(out) == 0 {
		return scheduler.DefaultLanes()
	}
	return out
}

// resolveBackgroundProvider picks the LLM provider+model for background workers
// (vault enrichment, consolidation). Fallback chain:
//
//	llm.provider/model → background.provider/model → agent.default_provider/model → first registered provider.
func resolveBackgroundProvider(cfg *config.Config, reg *providers.Registry) (providers.Provider, string) {
	try := func(name, model string) (providers.Provider, string, bool) {
		if name == "" {
			return nil, "", false
		}
		p, err := reg.GetForTenant(providers.MasterTenantID, name)
		if err != nil || p == nil {
			return nil, "", false
		}
		if model == "" {
			model = p.DefaultModel()
		}
		return p, model, true
	}

	// 1. Explicit background config
	if p, m, ok := try(cfg.Gateway.BackgroundProvider, cfg.Gateway.BackgroundModel); ok {
		return p, m
	}
	// 2. Agent default provider
	if p, m, ok := try(cfg.Agents.Defaults.Provider, cfg.Agents.Defaults.Model); ok {
		return p, m
	}
	// 3. First registered provider (legacy fallback)
	if names := reg.ListForTenant(providers.MasterTenantID); len(names) > 0 {
		if p, m, ok := try(names[0], ""); ok {
			return p, m
		}
	}
	return nil, ""
}
