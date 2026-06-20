package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// pgAutoInjector implements AutoInjector backed by the unified memory search chain.
type pgAutoInjector struct {
	memStore      store.MemoryStore
	episodicStore store.EpisodicStore
	metricsStore  store.EvolutionMetricsStore // nil = metrics disabled
	cacheMu       sync.Mutex
	cache         map[string]cachedInjectResult
}

type cachedInjectResult struct {
	result   InjectResult
	cachedAt time.Time
}

const autoInjectCacheTTL = 20 * time.Second
const autoInjectFallbackThreshold = 0.15

// NewAutoInjector creates an AutoInjector backed by unified memory search.
func NewAutoInjector(ms store.MemoryStore, es store.EpisodicStore, metrics store.EvolutionMetricsStore) AutoInjector {
	return &pgAutoInjector{
		memStore:      ms,
		episodicStore: es,
		metricsStore:  metrics,
		cache:         make(map[string]cachedInjectResult),
	}
}

// Inject searches unified memory results and formats a prompt section.
func (a *pgAutoInjector) Inject(ctx context.Context, params InjectParams) (*InjectResult, error) {
	if a.memStore == nil {
		return &InjectResult{}, nil
	}
	if isTrivialMessage(params.UserMessage) {
		return &InjectResult{}, nil
	}

	maxEntries := params.MaxEntries
	if maxEntries <= 0 {
		maxEntries = 5
	}
	threshold := params.Threshold
	if threshold <= 0 {
		threshold = 0.3
	}
	maxTokens := params.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 200
	}

	// Phase 9: context-aware recall. When the caller supplied RecentContext,
	// build a richer search query that captures conversational intent. Without
	// this, vector search on "what's my favorite?" misses memories about the
	// topic under discussion. With it, the query embedding captures the
	// follow-up semantics and returns materially better matches.
	searchQuery := buildRecallQuery(params.UserMessage, params.RecentContext)
	cacheKey := buildAutoInjectCacheKey(params, searchQuery, maxEntries, maxTokens, threshold)
	if cached, ok := a.getCachedInjectResult(cacheKey); ok {
		return cached, nil
	}

	results, err := UnifiedSearch(
		ctx,
		a.memStore,
		a.episodicStore,
		searchQuery,
		params.AgentID,
		params.UserID,
		"",
		store.MemorySearchOptions{
			MaxResults: maxEntries * 2,
			MinScore:   threshold,
		},
	)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 && threshold > autoInjectFallbackThreshold {
		fallbackResults, fallbackErr := UnifiedSearch(
			ctx,
			a.memStore,
			a.episodicStore,
			searchQuery,
			params.AgentID,
			params.UserID,
			"",
			store.MemorySearchOptions{
				MaxResults: maxEntries * 2,
				MinScore:   autoInjectFallbackThreshold,
			},
		)
		if fallbackErr != nil {
			return nil, fallbackErr
		}
		results = fallbackResults
	}
	if len(results) == 0 {
		return &InjectResult{}, nil
	}

	// Build prompt section from L0 abstracts
	var sb strings.Builder
	header := "## Memory Context\n\nRelevant memories from past sessions (use memory_search for details):\n"
	sb.WriteString(header)
	usedTokens := approxTokenCount(header)

	injected := 0
	var topScore float64
	for _, r := range results {
		if injected >= maxEntries {
			break
		}
		if r.Snippet == "" {
			continue
		}
		linePrefix := "- "
		lineSuffix := "\n"
		remaining := maxTokens - usedTokens - approxTokenCount(linePrefix) - approxTokenCount(lineSuffix)
		if remaining <= 0 {
			break
		}
		snippet := clipTextToApproxTokens(strings.TrimSpace(r.Snippet), remaining)
		if snippet == "" {
			break
		}
		sb.WriteString(linePrefix)
		sb.WriteString(snippet)
		sb.WriteString(lineSuffix)
		injected++
		usedTokens += approxTokenCount(linePrefix) + approxTokenCount(snippet) + approxTokenCount(lineSuffix)
		if r.Score > topScore {
			topScore = r.Score
		}
	}

	if injected == 0 {
		return &InjectResult{MatchCount: len(results)}, nil
	}

	result := &InjectResult{
		Section:    sb.String(),
		MatchCount: len(results),
		Injected:   injected,
		TopScore:   topScore,
	}
	a.setCachedInjectResult(cacheKey, result)

	// Record retrieval metric non-blocking (best-effort).
	a.recordRetrievalMetric(params, result)

	return result, nil
}

// recordRetrievalMetric records an auto-inject retrieval metric in a background goroutine.
func (a *pgAutoInjector) recordRetrievalMetric(params InjectParams, result *InjectResult) {
	if a.metricsStore == nil || params.TenantID == "" {
		return
	}
	tenantID, err := uuid.Parse(params.TenantID)
	if err != nil {
		return
	}
	agentID, err := uuid.Parse(params.AgentID)
	if err != nil {
		return
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(store.WithTenantID(context.Background(), tenantID), 5*time.Second)
		defer cancel()
		value, _ := json.Marshal(map[string]any{
			"result_count":  result.MatchCount,
			"injected":      result.Injected,
			"top_score":     result.TopScore,
			"used_in_reply": result.Injected > 0,
		})
		if err := a.metricsStore.RecordMetric(bgCtx, store.EvolutionMetric{
			ID:         uuid.New(),
			TenantID:   tenantID,
			AgentID:    agentID,
			MetricType: store.MetricRetrieval,
			MetricKey:  "auto_inject",
			Value:      value,
		}); err != nil {
			slog.Debug("evolution.metric.auto_inject_failed", "error", err)
		}
	}()
}

func clipTextToApproxTokens(text string, maxTokens int) string {
	text = strings.TrimSpace(text)
	if text == "" || maxTokens <= 0 {
		return ""
	}
	if approxTokenCount(text) <= maxTokens {
		return text
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	best := ""
	for lo < hi {
		mid := (lo + hi) / 2
		candidate := strings.TrimSpace(string(runes[:mid]))
		if candidate == "" {
			lo = mid + 1
			continue
		}
		withEllipsis := candidate + "..."
		if approxTokenCount(withEllipsis) <= maxTokens {
			best = withEllipsis
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return best
}

func approxTokenCount(text string) int {
	if text == "" {
		return 0
	}
	asciiRunes := 0
	otherRunes := 0
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
		case r <= unicode.MaxASCII:
			asciiRunes++
		default:
			otherRunes++
		}
	}
	tokens := otherRunes + (asciiRunes+3)/4
	if tokens == 0 {
		return 1
	}
	return tokens
}

func buildAutoInjectCacheKey(params InjectParams, searchQuery string, maxEntries, maxTokens int, threshold float64) string {
	return fmt.Sprintf("%s|%s|%s|%d|%d|%.4f",
		params.AgentID,
		params.UserID,
		searchQuery,
		maxEntries,
		maxTokens,
		threshold,
	)
}

func (a *pgAutoInjector) getCachedInjectResult(key string) (*InjectResult, bool) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	entry, ok := a.cache[key]
	if !ok {
		return nil, false
	}
	if time.Since(entry.cachedAt) > autoInjectCacheTTL {
		delete(a.cache, key)
		return nil, false
	}
	result := entry.result
	return &result, true
}

func (a *pgAutoInjector) setCachedInjectResult(key string, result *InjectResult) {
	if result == nil {
		return
	}
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	now := time.Now()
	for k, v := range a.cache {
		if now.Sub(v.cachedAt) > autoInjectCacheTTL {
			delete(a.cache, k)
		}
	}
	a.cache[key] = cachedInjectResult{
		result:   *result,
		cachedAt: now,
	}
}
