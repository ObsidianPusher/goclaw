package agent

import (
	"context"
	"log/slog"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

const compactionRequestSafetyBufferTokens = 512

// compactionSummaryPrompt is the structured summarization instruction used by both
// mid-loop compaction and background summarization. Matching OpenClaw TS compaction.ts
// MERGE_SUMMARIES_INSTRUCTIONS + IDENTIFIER_PRESERVATION_INSTRUCTIONS.
const compactionSummaryPrompt = `Summarize this conversation so the agent can resume work.

Preserve:
- active tasks and status
- pending subagent/team tasks
- waiting-for states and future expectations
- batch progress
- last user request and current work
- decisions, rationale, TODOs, open questions, constraints
- promised follow-ups

Keep opaque identifiers exactly as written: UUIDs, hashes, IDs, tokens, keys, hostnames, IPs, ports, URLs, file names.
Prefer recent context over older history.

Conversation to summarize:

`

// compactMessagesInPlace summarizes the first ~70% of messages into a condensed
// summary, keeping the last ~30% intact. Operates purely on the local messages
// slice — no session state touched, no locks needed.
// Returns nil on failure (caller keeps original messages).
func (l *Loop) compactMessagesInPlace(ctx context.Context, messages []providers.Message) []providers.Message {
	if len(messages) < 6 {
		return nil
	}

	// Resolve keepCount from compaction config (same defaults as maybeSummarize).
	keepCount := 4
	if l.compactionCfg != nil && l.compactionCfg.KeepLastMessages > 0 {
		keepCount = l.compactionCfg.KeepLastMessages
	}
	// Ensure we keep at least 30% of messages.
	if minKeep := len(messages) * 3 / 10; minKeep > keepCount {
		keepCount = minKeep
	}

	splitIdx := historySplitIndexByBlocks(messages, keepCount, 0.3)
	if splitIdx <= 1 {
		return nil
	}

	adjustedSplitIdx, prompt, inTokens, ok := l.fitCompactionRequest(
		messages,
		splitIdx,
		func(toSummarize []providers.Message) string {
			return compactionSummaryPrompt + renderMessagesForCompaction(toSummarize)
		},
	)
	if !ok {
		slog.Warn("mid_loop_compaction_skipped_oversized",
			"agent", l.id,
			"original_split_idx", splitIdx,
			"context_window", l.resolveCompactionContextWindow(),
		)
		return nil
	}

	// Build summary input (same pattern as maybeSummarize in loop_history.go).
	toSummarize := messages[:adjustedSplitIdx]

	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	slog.Info("compact_budget", "agent", l.id, "in_tokens", inTokens, "out_tokens", dynamicSummaryMax(inTokens))
	resp, err := l.provider.Chat(sctx, providers.ChatRequest{
		Messages: []providers.Message{{
			Role:    "user",
			Content: prompt,
		}},
		Model:   l.model,
		Options: map[string]any{"max_tokens": dynamicSummaryMax(inTokens), "temperature": 0.3},
	})
	if err != nil {
		slog.Warn("mid_loop_compaction_failed", "agent", l.id, "error", err)
		return nil
	}

	// Collect MediaRefs from compacted messages (keep up to 30 most recent).
	const maxPreservedMediaRefs = 30
	var preservedRefs []providers.MediaRef
	for i := len(toSummarize) - 1; i >= 0 && len(preservedRefs) < maxPreservedMediaRefs; i-- {
		for _, ref := range toSummarize[i].MediaRefs {
			preservedRefs = append(preservedRefs, ref)
			if len(preservedRefs) >= maxPreservedMediaRefs {
				break
			}
		}
	}

	summary := providers.Message{
		Role:      "user",
		Content:   "[Summary of earlier conversation]\n" + SanitizeAssistantContent(resp.Content),
		MediaRefs: preservedRefs,
	}
	result := make([]providers.Message, 0, 1+keepCount)
	result = append(result, summary)
	result = append(result, messages[adjustedSplitIdx:]...)

	slog.Info("mid_loop_compacted",
		"agent", l.id,
		"original_msgs", len(messages),
		"summarized", adjustedSplitIdx,
		"kept", len(result))

	return result
}

// dynamicSummaryMax returns the output-token budget for a compaction or
// summarization call, scaled to input size. Formula: in/25 (~4% compression),
// clamped to [1024, 8192]. Floor keeps short summaries coherent; cap prevents
// runaway output billing on pathological inputs.
func dynamicSummaryMax(inputTokens int) int {
	out := max(inputTokens/25, 1024)
	if out > 8192 {
		out = 8192
	}
	return out
}

// estimateSummaryInputTokens returns a best-effort input-token count. Prefers
// TokenCounter when attached; else rune/3 fallback (~±15% for UTF-8).
func (l *Loop) estimateSummaryInputTokens(messages []providers.Message) int {
	if l.tokenCounter != nil {
		return l.tokenCounter.CountMessages(l.model, messages)
	}
	total := 0
	for _, m := range messages {
		total += len([]rune(m.Content)) / 3
	}
	return total
}

func (l *Loop) countCompactionPromptTokens(prompt string) int {
	if l.tokenCounter != nil {
		return l.tokenCounter.CountMessages(l.model, []providers.Message{{Role: "user", Content: prompt}})
	}
	return len([]rune(prompt)) / 3
}

func (l *Loop) resolveCompactionContextWindow() int {
	contextWindow := l.contextWindow
	if l.modelRegistry == nil || l.model == "" || l.provider == nil {
		return contextWindow
	}
	spec := l.modelRegistry.Resolve(l.provider.Name(), l.model)
	if spec == nil || spec.ContextWindow <= 0 {
		return contextWindow
	}
	if contextWindow > 0 {
		return min(contextWindow, spec.ContextWindow)
	}
	return spec.ContextWindow
}

func compactionSplitCandidates(msgs []providers.Message, initialSplitIdx int) []int {
	if len(msgs) == 0 || initialSplitIdx <= 0 {
		return nil
	}
	blocks := buildHistoryBlocks(msgs)
	if len(blocks) == 0 {
		return []int{initialSplitIdx}
	}
	candidates := make([]int, 0, len(blocks))
	seen := make(map[int]struct{}, len(blocks))
	if initialSplitIdx > 0 {
		candidates = append(candidates, initialSplitIdx)
		seen[initialSplitIdx] = struct{}{}
	}
	for i := len(blocks) - 1; i >= 0; i-- {
		start := blocks[i].Start
		if start <= 0 || start >= initialSplitIdx {
			continue
		}
		if _, ok := seen[start]; ok {
			continue
		}
		candidates = append(candidates, start)
		seen[start] = struct{}{}
	}
	return candidates
}

func (l *Loop) fitCompactionRequest(
	msgs []providers.Message,
	initialSplitIdx int,
	buildPrompt func(toSummarize []providers.Message) string,
) (splitIdx int, prompt string, inputTokens int, ok bool) {
	if initialSplitIdx <= 0 || initialSplitIdx >= len(msgs) || buildPrompt == nil {
		return 0, "", 0, false
	}
	contextWindow := l.resolveCompactionContextWindow()
	candidates := compactionSplitCandidates(msgs, initialSplitIdx)
	if len(candidates) == 0 {
		return 0, "", 0, false
	}
	for _, candidate := range candidates {
		toSummarize := msgs[:candidate]
		prompt = buildPrompt(toSummarize)
		inputTokens = l.countCompactionPromptTokens(prompt)
		if contextWindow <= 0 {
			return candidate, prompt, inputTokens, true
		}
		if inputTokens+dynamicSummaryMax(inputTokens)+compactionRequestSafetyBufferTokens <= contextWindow {
			return candidate, prompt, inputTokens, true
		}
	}
	return 0, "", 0, false
}
