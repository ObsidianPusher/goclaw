package pipeline

import (
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

// computeHistoryBudget resolves the effective history budget for the current run.
// It mirrors PruneStage's budget math so overflow recovery and prune use the
// same threshold without duplicating the constants inline.
func computeHistoryBudget(state *RunState, cfg PipelineConfig) int {
	contextWindow := state.Context.EffectiveContextWindow
	if contextWindow == 0 {
		contextWindow = cfg.ContextWindow
	}
	budget := contextWindow - state.Context.OverheadTokens - cfg.MaxTokens - cfg.ReserveTokens
	historyShare := config.DefaultHistoryShare
	if cfg.Compaction != nil && cfg.Compaction.MaxHistoryShare > 0 {
		historyShare = cfg.Compaction.MaxHistoryShare
	}
	shareBudget := int(float64(contextWindow) * historyShare)
	if shareBudget > 0 && shareBudget < budget {
		budget = shareBudget
	}
	return budget
}

// trimHistoryToBudget keeps the newest contiguous suffix that fits within the
// history budget. It prefers cutting on user-message boundaries so the model
// sees whole recent turns instead of a broken partial prefix.
//
// This is a local, truncate-only fallback used on the hot path when we must
// avoid a blocking LLM compaction call. The persisted session history is left
// untouched; background compaction can still summarize the full transcript.
func trimHistoryToBudget(
	msgs []providers.Message,
	budget int,
	countMessages func([]providers.Message) int,
	sanitize func([]providers.Message) ([]providers.Message, int),
) ([]providers.Message, bool) {
	if len(msgs) == 0 || budget <= 0 || countMessages == nil {
		return nil, false
	}
	if countMessages(msgs) <= budget {
		return nil, false
	}

	userStarts := make([]int, 0, len(msgs))
	for i, msg := range msgs {
		if msg.Role == "user" {
			userStarts = append(userStarts, i)
		}
	}

	candidates := make([]int, 0, len(userStarts)+len(msgs))
	candidates = append(candidates, userStarts...)
	for i := range msgs {
		candidates = append(candidates, i)
	}

	seen := make(map[int]struct{}, len(candidates))
	for _, start := range candidates {
		if _, ok := seen[start]; ok {
			continue
		}
		seen[start] = struct{}{}

		suffix := append([]providers.Message(nil), msgs[start:]...)
		if sanitize != nil {
			suffix, _ = sanitize(suffix)
		}
		if len(suffix) == 0 {
			continue
		}
		if countMessages(suffix) <= budget {
			return suffix, true
		}
	}

	suffix := []providers.Message{msgs[len(msgs)-1]}
	if sanitize != nil {
		suffix, _ = sanitize(suffix)
	}
	if len(suffix) == 0 {
		return nil, false
	}
	if countMessages(suffix) <= budget {
		return suffix, true
	}
	return nil, false
}
