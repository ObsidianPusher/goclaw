package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	memsearch "github.com/nextlevelbuilder/goclaw/internal/memory"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// MemorySearchTool implements the memory_search tool for unified memory search.
type MemorySearchTool struct {
	memStore      store.MemoryStore
	episodicStore store.EpisodicStore
	metricsStore  store.EvolutionMetricsStore
	hasKG         bool
}

func NewMemorySearchTool() *MemorySearchTool { return &MemorySearchTool{} }

func (t *MemorySearchTool) SetMemoryStore(ms store.MemoryStore)     { t.memStore = ms }
func (t *MemorySearchTool) SetEpisodicStore(es store.EpisodicStore) { t.episodicStore = es }
func (t *MemorySearchTool) SetEvolutionMetricsStore(ms store.EvolutionMetricsStore) {
	t.metricsStore = ms
}
func (t *MemorySearchTool) SetHasKG(has bool) { t.hasKG = has }

func (t *MemorySearchTool) Name() string { return "memory_search" }

func (t *MemorySearchTool) Description() string {
	return "Search long-term memory for prior conversations, decisions, preferences, todos, and memory documents. Supports query variants plus optional route, source, and path filters. Returns structured JSON with status, route, scores, and snippets."
}

func (t *MemorySearchTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{
				"type":        "string",
				"description": "Primary natural language search query.",
			},
			"query_variants": map[string]any{
				"type":        "array",
				"description": "Optional alternative phrasings, aliases, or multilingual variants of the query.",
				"items": map[string]any{
					"type": "string",
				},
			},
			"maxResults": map[string]any{
				"type":        "number",
				"description": "Maximum number of results to return (default: 6)",
			},
			"minScore": map[string]any{
				"type":        "number",
				"description": "Minimum relevance score threshold (0-1)",
			},
			"depth": map[string]any{
				"type":        "string",
				"description": "Result depth: l0 (abstracts only), l1 (overview), l2 (full content). Default: l1.",
				"enum":        []string{"l0", "l1", "l2"},
			},
			"source": map[string]any{
				"type":        "string",
				"description": "Optional durable-memory source filter, such as 'memory' or 'sessions'.",
			},
			"path_prefix": map[string]any{
				"type":        "string",
				"description": "Optional memory document path prefix filter for durable document search.",
			},
			"route": map[string]any{
				"type":        "string",
				"description": "Search route: auto, documents, episodic, or recent. Defaults to auto.",
				"enum":        []string{"auto", "documents", "episodic", "recent"},
			},
		},
		"required": []string{"query"},
	}
}

func (t *MemorySearchTool) Execute(ctx context.Context, args map[string]any) *Result {
	query, _ := args["query"].(string)
	if query == "" {
		return ErrorResult("query parameter is required")
	}

	var maxResults int
	var minScore float64
	if mr, ok := args["maxResults"].(float64); ok {
		maxResults = int(mr)
	}
	if ms, ok := args["minScore"].(float64); ok {
		minScore = ms
	}
	source, _ := args["source"].(string)
	pathPrefix, _ := args["path_prefix"].(string)
	route, _ := args["route"].(string)

	agentID := store.AgentIDFromContext(ctx)
	if t.memStore == nil || agentID == uuid.Nil {
		return ErrorResult("memory system not available")
	}

	userID := store.MemoryUserID(ctx)
	searchOpts := store.MemorySearchOptions{
		MaxResults: maxResults,
		MinScore:   minScore,
		Source:     strings.TrimSpace(source),
		PathPrefix: strings.TrimSpace(pathPrefix),
		Route:      normalizeMemoryRoute(route),
	}
	if mc := MemoryConfigFromCtx(ctx); mc != nil {
		if mc.MaxResults > 0 && searchOpts.MaxResults <= 0 {
			searchOpts.MaxResults = mc.MaxResults
		}
		if mc.MinScore > 0 && searchOpts.MinScore <= 0 {
			searchOpts.MinScore = mc.MinScore
		}
	}
	if searchOpts.MaxResults <= 0 {
		searchOpts.MaxResults = 5
	}

	agentStr := agentID.String()
	queryVariants := normalizeQueryVariants(query, args["query_variants"])
	results, variantsUsed, err := t.searchAcrossVariants(ctx, queryVariants, agentStr, userID, LeaderAgentIDFromCtx(ctx), searchOpts)
	if err != nil {
		return ErrorResult(fmt.Sprintf("memory search failed: %v", err))
	}

	type taggedResult struct {
		Tier       string  `json:"tier"`
		Path       string  `json:"path,omitempty"`
		StartLine  int     `json:"start_line,omitempty"`
		EndLine    int     `json:"end_line,omitempty"`
		Score      float64 `json:"score"`
		Snippet    string  `json:"snippet,omitempty"`
		Source     string  `json:"source,omitempty"`
		Scope      string  `json:"scope,omitempty"`
		L0         string  `json:"l0_abstract,omitempty"`
		EpisodicID string  `json:"episodic_id,omitempty"`
		SessionKey string  `json:"session_key,omitempty"`
	}

	topScore := 0.0
	combined := make([]taggedResult, 0, len(results))
	for _, r := range results {
		if r.Score > topScore {
			topScore = r.Score
		}
		item := taggedResult{
			Tier:      r.Kind,
			Path:      r.Path,
			StartLine: r.StartLine,
			EndLine:   r.EndLine,
			Score:     r.Score,
			Snippet:   r.Snippet,
			Source:    r.Source,
			Scope:     r.Scope,
		}
		if r.Kind == "episodic" {
			item.L0 = r.Snippet
			item.EpisodicID = r.EpisodicID
			item.SessionKey = r.SessionKey
		}
		combined = append(combined, item)
	}

	status := "ok"
	message := ""
	if len(combined) == 0 {
		status = "no_results"
		message = "No memory results found for query: " + query
	} else if topScore < memorySearchLowConfidenceThreshold {
		status = "low_confidence"
		message = "Memory search found low-confidence matches. Validate before relying on them."
	}

	output := map[string]any{
		"status":              status,
		"message":             message,
		"route":               resolvedMemoryRouteLabel(query, searchOpts.Route),
		"query":               query,
		"query_variants_used": variantsUsed,
		"top_score":           topScore,
		"results":             combined,
		"count":               len(combined),
	}
	if t.hasKG {
		output["hint"] = "Also run knowledge_graph_search if the query involves people, teams, projects, or connections between entities."
	}
	if hasEpisodicSearchResult(results) {
		output["episodic_hint"] = "Use memory_expand(id) for full details on episodic memories."
	}
	data, _ := json.MarshalIndent(output, "", "  ")

	t.recordRetrievalMetric(ctx, len(combined), results)
	t.recordEpisodicRecall(ctx, results)

	return NewResult(string(data))
}

const memorySearchLowConfidenceThreshold = 0.55

func normalizeQueryVariants(primary string, raw any) []string {
	queries := []string{primary}
	switch v := raw.(type) {
	case []string:
		queries = append(queries, v...)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				queries = append(queries, s)
			}
		}
	}

	seen := make(map[string]struct{}, len(queries))
	out := make([]string, 0, len(queries))
	for _, candidate := range queries {
		trimmed := strings.TrimSpace(candidate)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func normalizeMemoryRoute(route string) string {
	switch strings.ToLower(strings.TrimSpace(route)) {
	case "documents", "document", "docs":
		return "documents"
	case "episodic", "episodes", "recent-only":
		return "episodic"
	case "recent":
		return "recent"
	default:
		return "auto"
	}
}

func resolvedMemoryRouteLabel(query, explicit string) string {
	switch normalizeMemoryRoute(explicit) {
	case "documents", "episodic", "recent":
		return normalizeMemoryRoute(explicit)
	default:
		q := strings.ToLower(strings.TrimSpace(query))
		for _, token := range []string{"最近", "刚刚", "今天", "昨天", "上次", "latest", "recent"} {
			if strings.Contains(q, token) {
				return "recent"
			}
		}
		for _, token := range []string{".md", ".json", ".yaml", "/", "配置", "文件", "path", "config", "error", "报错"} {
			if strings.Contains(q, token) {
				return "documents"
			}
		}
		return "general"
	}
}

func (t *MemorySearchTool) searchAcrossVariants(
	ctx context.Context,
	queries []string,
	agentID, userID, leaderID string,
	searchOpts store.MemorySearchOptions,
) ([]memsearch.SearchItem, []string, error) {
	if len(queries) == 0 {
		return nil, nil, nil
	}

	type dedupeKey struct {
		Kind       string
		Path       string
		StartLine  int
		EndLine    int
		EpisodicID string
		SessionKey string
	}

	combined := make(map[dedupeKey]memsearch.SearchItem, searchOpts.MaxResults)
	used := make([]string, 0, len(queries))
	bestScore := 0.0
	for _, query := range queries {
		results, err := memsearch.UnifiedSearch(ctx, t.memStore, t.episodicStore, query, agentID, userID, leaderID, searchOpts)
		if err != nil {
			return nil, used, err
		}
		used = append(used, query)
		for _, item := range results {
			key := dedupeKey{
				Kind:       item.Kind,
				Path:       item.Path,
				StartLine:  item.StartLine,
				EndLine:    item.EndLine,
				EpisodicID: item.EpisodicID,
				SessionKey: item.SessionKey,
			}
			existing, ok := combined[key]
			if !ok || item.Score > existing.Score {
				combined[key] = item
			}
			if item.Score > bestScore {
				bestScore = item.Score
			}
		}
		if len(combined) >= searchOpts.MaxResults && bestScore >= memorySearchLowConfidenceThreshold {
			break
		}
	}

	items := make([]memsearch.SearchItem, 0, len(combined))
	for _, item := range combined {
		items = append(items, item)
	}
	slices.SortStableFunc(items, func(a, b memsearch.SearchItem) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		case a.Kind < b.Kind:
			return -1
		case a.Kind > b.Kind:
			return 1
		case a.Path < b.Path:
			return -1
		case a.Path > b.Path:
			return 1
		case a.StartLine < b.StartLine:
			return -1
		case a.StartLine > b.StartLine:
			return 1
		default:
			return 0
		}
	})
	if len(items) > searchOpts.MaxResults && searchOpts.MaxResults > 0 {
		items = items[:searchOpts.MaxResults]
	}
	return items, used, nil
}

func hasEpisodicSearchResult(results []memsearch.SearchItem) bool {
	for _, r := range results {
		if r.Kind == "episodic" {
			return true
		}
	}
	return false
}

func (t *MemorySearchTool) recordEpisodicRecall(ctx context.Context, results []memsearch.SearchItem) {
	if t.episodicStore == nil || len(results) == 0 {
		return
	}
	tenantID := store.TenantIDFromContext(ctx)
	if tenantID == uuid.Nil {
		return
	}
	hits := make([]store.EpisodicSearchResult, 0, len(results))
	for _, r := range results {
		if r.Kind != "episodic" || r.EpisodicID == "" {
			continue
		}
		hits = append(hits, store.EpisodicSearchResult{
			EpisodicID: r.EpisodicID,
			L0Abstract: r.Snippet,
			Score:      r.Score,
			SessionKey: r.SessionKey,
		})
	}
	if len(hits) == 0 {
		return
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(store.WithTenantID(context.Background(), tenantID), 5*time.Second)
		defer cancel()
		for _, r := range hits {
			if err := t.episodicStore.RecordRecall(bgCtx, r.EpisodicID, r.Score); err != nil {
				slog.Debug("memory.recall.record_failed", "episodic_id", r.EpisodicID, "error", err)
			}
		}
	}()
}

func (t *MemorySearchTool) recordRetrievalMetric(ctx context.Context, resultCount int, results []memsearch.SearchItem) {
	if t.metricsStore == nil {
		return
	}
	tenantID := store.TenantIDFromContext(ctx)
	if tenantID == uuid.Nil {
		return
	}
	agentID := store.AgentIDFromContext(ctx)
	var topScore float64
	for _, r := range results {
		if r.Kind == "episodic" && r.Score > topScore {
			topScore = r.Score
		}
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(store.WithTenantID(context.Background(), tenantID), 5*time.Second)
		defer cancel()
		value, _ := json.Marshal(map[string]any{
			"result_count":  resultCount,
			"top_score":     topScore,
			"used_in_reply": resultCount > 0,
		})
		if err := t.metricsStore.RecordMetric(bgCtx, store.EvolutionMetric{
			ID:         uuid.New(),
			TenantID:   tenantID,
			AgentID:    agentID,
			MetricType: store.MetricRetrieval,
			MetricKey:  "memory_search",
			Value:      value,
		}); err != nil {
			slog.Debug("evolution.metric.memory_search_failed", "error", err)
		}
	}()
}

// MemoryGetTool implements the memory_get tool for reading specific memory files.
type MemoryGetTool struct {
	memStore store.MemoryStore
}

func NewMemoryGetTool() *MemoryGetTool                       { return &MemoryGetTool{} }
func (t *MemoryGetTool) SetMemoryStore(ms store.MemoryStore) { t.memStore = ms }
func (t *MemoryGetTool) Name() string                        { return "memory_get" }
func (t *MemoryGetTool) Description() string {
	return "Safe snippet read from MEMORY.md or memory/*.md with optional from/lines; use after memory_search to pull only the needed lines and keep context small."
}

func (t *MemoryGetTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Relative path to memory file (e.g., 'MEMORY.md' or 'memory/notes.md')",
			},
			"from": map[string]any{
				"type":        "number",
				"description": "Start line number (1-indexed). Omit to read from beginning.",
			},
			"lines": map[string]any{
				"type":        "number",
				"description": "Number of lines to read. Omit to read entire file.",
			},
		},
		"required": []string{"path"},
	}
}

func (t *MemoryGetTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	if path == "" {
		return ErrorResult("path parameter is required")
	}
	if err := rejectDreamingPath(path); err != nil {
		return ErrorResult(err.Error())
	}

	var fromLine, numLines int
	if from, ok := args["from"].(float64); ok {
		fromLine = int(from)
	}
	if lines, ok := args["lines"].(float64); ok {
		numLines = int(lines)
	}

	agentID := store.AgentIDFromContext(ctx)
	if t.memStore == nil || agentID == uuid.Nil {
		return ErrorResult("memory system not available")
	}
	userID := store.MemoryUserID(ctx)
	agentStr := agentID.String()

	content, err := t.memStore.GetDocument(ctx, agentStr, userID, path)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to read %s: %v", path, err))
	}
	text := extractLines(content, fromLine, numLines)
	if text == "" {
		return NewResult(fmt.Sprintf("File %s is empty or the specified range has no content.", path))
	}

	data, _ := json.MarshalIndent(map[string]any{"path": path, "text": text}, "", "  ")
	return NewResult(string(data))
}

func extractLines(content string, fromLine, numLines int) string {
	if fromLine <= 0 && numLines <= 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	start := 0
	if fromLine > 0 {
		start = fromLine - 1
	}
	if start >= len(lines) {
		return ""
	}
	end := len(lines)
	if numLines > 0 && start+numLines < end {
		end = start + numLines
	}
	return strings.Join(lines[start:end], "\n")
}
