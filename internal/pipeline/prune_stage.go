package pipeline

import (
	"context"
	"log/slog"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/eventbus"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

// PruneStage runs every iteration. 2-phase pruning:
//   - Phase 1 (70% budget): soft trim via PruneMessages callback
//   - Phase 2 (100% budget): local truncate-only fallback
//
// The hot path never blocks on memory flush or LLM compaction. Those now run
// after the turn via background summarization.
type PruneStage struct {
	deps        *PipelineDeps
	memoryFlush *MemoryFlushStage
	result      StageResult
}

// NewPruneStage creates a PruneStage with inline memory flush.
func NewPruneStage(deps *PipelineDeps, memFlush *MemoryFlushStage) *PruneStage {
	return &PruneStage{deps: deps, memoryFlush: memFlush, result: Continue}
}

func (s *PruneStage) Name() string        { return "prune" }
func (s *PruneStage) Result() StageResult { return s.result }

// defaultCachePruneTTL is used when cfg.TTL is empty or invalid.
const defaultCachePruneTTL = 5 * time.Minute

// parseTTL parses a Go duration string (e.g. "5m"). Falls back to 5m default on
// empty/invalid input with a warning log. Negative durations treated as invalid.
func parseTTL(s string) time.Duration {
	if s == "" {
		return defaultCachePruneTTL
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		slog.Warn("context_pruning: invalid ttl, using 5m default", "ttl", s, "err", err)
		return defaultCachePruneTTL
	}
	return d
}

// Execute checks history tokens against budget, prunes/compacts as needed.
func (s *PruneStage) Execute(ctx context.Context, state *RunState) (StageResult, error) {
	s.result = Continue
	budget := computeHistoryBudget(state, s.deps.Config)
	if budget <= 0 {
		return Continue, nil // no history budget, nothing to prune
	}
	state.Prune.HistoryBudget = budget

	// Count current history tokens
	historyTokens := s.countHistory(state)
	state.Prune.HistoryTokens = historyTokens
	tokensBefore := historyTokens

	softThreshold := budget * 70 / 100
	if historyTokens <= softThreshold {
		return Continue, nil // under budget, no action needed
	}

	sessionKey := state.Input.SessionKey
	skipSoftPrune := false

	// Cache-TTL gate (provider-aware, per-session).
	// Only activates when all 4 callbacks are wired and mode == "cache-ttl".
	if s.deps.GetPruningConfig != nil && s.deps.GetProviderCaps != nil && s.deps.GetCacheTouch != nil {
		cfg := config.NormalizeContextPruningConfig(s.deps.GetPruningConfig())
		if cfg == nil {
			cfg = &config.ContextPruningConfig{Mode: "cache-ttl"}
		}
		if cfg != nil && cfg.Mode == "cache-ttl" {
			caps := s.deps.GetProviderCaps()
			if caps.CacheControl {
				ttl := parseTTL(cfg.TTL)
				touch := s.deps.GetCacheTouch(sessionKey)
				if !touch.IsZero() && time.Since(touch) < ttl {
					if historyTokens <= budget {
						return Continue, nil // cache still live, below hard budget — preserve prefix
					}
					// Over hard budget despite live cache — safety valve: skip soft prune,
					// fall through to compaction only.
					slog.Info("context.cache_ttl_overridden",
						"session_key", sessionKey,
						"tokens", historyTokens,
						"budget", budget,
					)
					skipSoftPrune = true
				}
			}
		}
	}

	// Phase 1: soft prune at 70% budget (unless TTL gate routed to compact-only).
	var pruneStats PruneStats
	if !skipSoftPrune && s.deps.PruneMessages != nil {
		var pruned []providers.Message
		pruned, pruneStats = s.deps.PruneMessages(state.Messages.History(), budget)
		mutated := pruneStats.ResultsTrimmed > 0 || pruneStats.ResultsCleared > 0
		if mutated {
			// Sanitize after prune to fix broken tool_use/tool_result pairs.
			// Applied in-memory only — prune-induced orphans are ephemeral.
			if s.deps.SanitizeHistory != nil {
				pruned, _ = s.deps.SanitizeHistory(pruned)
			}
			state.Messages.SetHistory(pruned)
			if s.deps.PersistHistorySnapshot != nil && sessionKey != "" {
				if err := s.deps.PersistHistorySnapshot(ctx, sessionKey, pruned, false); err != nil {
					slog.Warn("prune: persist pruned history failed", "session_key", sessionKey, "err", err)
				}
			}
			historyTokens = s.countHistory(state)
			state.Prune.HistoryTokens = historyTokens
			// Match TS semantics: touch recorded ONLY after prune mutates messages.
			if s.deps.MarkCacheTouched != nil && sessionKey != "" {
				s.deps.MarkCacheTouched(sessionKey)
			}
		}
	}

	// Emit observability event + slog when pruning actually mutated messages.
	if pruneStats.ResultsTrimmed > 0 || pruneStats.ResultsCleared > 0 || pruneStats.Compacted {
		trigger := "soft"
		if pruneStats.Compacted {
			trigger = "compact"
		} else if pruneStats.ResultsCleared > 0 {
			trigger = "hard"
		}
		if s.deps.EventBus != nil {
			s.deps.EventBus.Publish(eventbus.DomainEvent{
				Type:     eventbus.EventContextPruned,
				SourceID: sessionKey,
				Payload: &eventbus.ContextPrunedPayload{
					SessionKey:     sessionKey,
					TokensBefore:   tokensBefore,
					TokensAfter:    historyTokens,
					Budget:         budget,
					ResultsTrimmed: pruneStats.ResultsTrimmed,
					ResultsCleared: pruneStats.ResultsCleared,
					Compacted:      pruneStats.Compacted,
					Trigger:        trigger,
				},
			})
		}
		slog.Info("context.pruned",
			"session_key", sessionKey,
			"tokens_before", tokensBefore,
			"tokens_after", historyTokens,
			"trimmed", pruneStats.ResultsTrimmed,
			"cleared", pruneStats.ResultsCleared,
			"compacted", pruneStats.Compacted,
			"trigger", trigger,
		)
	}

	if historyTokens <= budget {
		return Continue, nil // under budget after soft prune
	}

	// Hot-path guarantee: never run memory flush or LLM compaction inline during a
	// foreground answer. Instead, keep only the newest suffix in-memory and let
	// FinalizeStage schedule background summarization from persisted history.
	trimmed, ok := trimHistoryToBudget(state.Messages.History(), budget, func(msgs []providers.Message) int {
		if s.deps.TokenCounter == nil || len(msgs) == 0 {
			return 0
		}
		return s.deps.TokenCounter.CountMessages(state.Model, msgs)
	}, s.deps.SanitizeHistory)
	if !ok {
		slog.Warn("prune: history still over budget but no local trim candidate",
			"session_key", sessionKey,
			"tokens", historyTokens,
			"budget", budget,
		)
		return Continue, nil
	}

	state.Messages.ReplaceHistory(trimmed)
	state.Prune.MidLoopCompacted = false
	historyTokens = s.countHistory(state)
	state.Prune.HistoryTokens = historyTokens

	slog.Info("context.local_trimmed",
		"session_key", sessionKey,
		"tokens_before", tokensBefore,
		"tokens_after", historyTokens,
		"budget", budget,
		"mode", "deferred_compaction",
	)

	return Continue, nil
}

// countHistory counts history + pending tokens via TokenCounter.
func (s *PruneStage) countHistory(state *RunState) int {
	if s.deps.TokenCounter == nil {
		return 0
	}
	h := state.Messages.History()
	p := state.Messages.Pending()
	if len(h) == 0 && len(p) == 0 {
		return 0
	}
	msgs := make([]providers.Message, 0, len(h)+len(p))
	msgs = append(msgs, h...)
	msgs = append(msgs, p...)
	return s.deps.TokenCounter.CountMessages(state.Model, msgs)
}
