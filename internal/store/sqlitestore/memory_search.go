package sqlitestore

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

const (
	memoryCandidateDocLimit = 24
	memoryChunkFetchLimit   = 160
	memoryFTSPreciseWeight  = 1.0
	memoryFTSTrigramWeight  = 0.38
	memoryCoverageWeight    = 0.20
	memoryFuzzyWeight       = 0.14
	memoryDocRankWeight     = 0.13
	memoryCoreBoostWeight   = 0.09
)

// Search performs staged search over the latest memory document for each path
// in the current tenant. The chain is:
// 1. Candidate document selection
// 2. FTS5 precise + trigram retrieval
// 3. Hybrid ranking with fuzzy/coverage/document boosts
func (s *SQLiteMemoryStore) Search(ctx context.Context, query string, agentID, userID string, opts store.MemorySearchOptions) ([]store.MemorySearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}

	maxResults := opts.MaxResults
	if maxResults <= 0 {
		maxResults = s.cfg.MaxResults
	}
	if maxResults <= 0 {
		maxResults = 5
	}

	candidates, err := s.documentCandidates(ctx, query, opts.PathPrefix, memoryCandidateDocLimit)
	if err != nil {
		return nil, err
	}

	rows, err := s.ftsSearchRows(ctx, query, opts.PathPrefix, candidates)
	if err != nil {
		return nil, err
	}

	results := scoreAndCompressMemoryResults(query, rows, opts.MinScore, maxResults)
	return results, nil
}

type fuzzySearchRow struct {
	Path      string
	StartLine int
	EndLine   int
	Text      string
}

type scoredSearchRow struct {
	fuzzySearchRow
	PreciseBM25 float64
	TrigramBM25 float64
	DocumentRank float64
	Coverage     float64
	FuzzyScore   float64
}

func (s *SQLiteMemoryStore) documentCandidates(ctx context.Context, query, pathPrefix string, limit int) (map[string]float64, error) {
	if limit <= 0 {
		limit = memoryCandidateDocLimit
	}

	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var q strings.Builder
	q.WriteString(`
		WITH ranked_docs AS (
			SELECT id, path, content, updated_at, created_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE tenant_id = ?`)
	args := []any{tid.String()}
	if prefixSQL, prefixArgs := buildPathPrefixFilter("path", pathPrefix); prefixSQL != "" {
		q.WriteString(prefixSQL)
		args = append(args, prefixArgs...)
	}
	q.WriteString(`
		)
		SELECT path, content, updated_at
		  FROM ranked_docs
		 WHERE rn = 1`)
	q.WriteString(` ORDER BY updated_at DESC LIMIT ?`)
	args = append(args, limit*3)

	rows, err := s.db.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type candidate struct {
		path  string
		score float64
	}

	ranked := make([]candidate, 0, limit*2)
	for rows.Next() {
		var path, content string
		var updatedAt sqliteTime
		if err := rows.Scan(&path, &content, &updatedAt); err != nil {
			continue
		}
		score := store.MemoryFuzzyScore(query, path, content)
		score += memoryDocumentBoost(path)
		ranked = append(ranked, candidate{path: path, score: score})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].path < ranked[j].path
		}
		return ranked[i].score > ranked[j].score
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	out := make(map[string]float64, len(ranked))
	for _, item := range ranked {
		out[item.path] = item.score
	}
	return out, nil
}

func (s *SQLiteMemoryStore) ftsSearchRows(ctx context.Context, query, pathPrefix string, candidates map[string]float64) ([]scoredSearchRow, error) {
	preciseQuery := buildFTSQuery(query)
	trigramQuery := buildFTSTrigramQuery(query)
	if preciseQuery == "" && trigramQuery == "" {
		return nil, nil
	}

	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var parts []string
	args := make([]any, 0, 8)
	if preciseQuery != "" {
		parts = append(parts, `
			SELECT path, start_line, end_line, text,
			       bm25(memory_chunks_fts_precise) AS bm25_precise,
			       0.0 AS bm25_trigram
			  FROM memory_chunks_fts_precise
			 WHERE tenant_id = ? AND memory_chunks_fts_precise MATCH ?`)
		args = append(args, tid.String(), preciseQuery)
	}
	if trigramQuery != "" {
		parts = append(parts, `
			SELECT path, start_line, end_line, text,
			       0.0 AS bm25_precise,
			       bm25(memory_chunks_fts_trigram) AS bm25_trigram
			  FROM memory_chunks_fts_trigram
			 WHERE tenant_id = ? AND memory_chunks_fts_trigram MATCH ?`)
		args = append(args, tid.String(), trigramQuery)
	}

	if len(parts) == 0 {
		return nil, nil
	}

	filterSQL, filterArgs := buildPathInFilter("path", candidates)
	args = append(args, filterArgs...)

	querySQL := `
		WITH candidates AS (
		` + strings.Join(parts, `
			UNION ALL
		`) + `
		)
		SELECT path, start_line, end_line, text,
		       MIN(bm25_precise) AS bm25_precise,
		       MIN(bm25_trigram) AS bm25_trigram
		  FROM candidates
		 WHERE 1=1 ` + filterSQL + `
		 GROUP BY path, start_line, end_line, text
		 ORDER BY bm25_precise ASC, bm25_trigram ASC
		 LIMIT ?`
	args = append(args, memoryChunkFetchLimit)

	rows, err := s.db.QueryContext(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	queryTokens := tokenizeMemorySearchText(query)
	var out []scoredSearchRow
	for rows.Next() {
		var row scoredSearchRow
		if err := rows.Scan(&row.Path, &row.StartLine, &row.EndLine, &row.Text, &row.PreciseBM25, &row.TrigramBM25); err != nil {
			continue
		}
		row.DocumentRank = candidates[row.Path]
		row.Coverage = memorySearchCoverage(queryTokens, row.Text)
		row.FuzzyScore = store.MemoryFuzzyScore(query, row.Path, row.Text)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func scoreAndCompressMemoryResults(query string, rows []scoredSearchRow, minScore float64, maxResults int) []store.MemorySearchResult {
	if len(rows) == 0 {
		return nil
	}

	type agg struct {
		result     store.MemorySearchResult
		docResults int
	}
	byPath := make(map[string]*agg)

	for _, row := range rows {
		score := scoreMemoryRow(query, row)
		if score <= 0 {
			continue
		}
		if minScore > 0 && score < minScore {
			continue
		}

		item, ok := byPath[row.Path]
		if !ok {
			byPath[row.Path] = &agg{
				result: store.MemorySearchResult{
					Path:      row.Path,
					StartLine: row.StartLine,
					EndLine:   row.EndLine,
					Score:     score,
					Snippet:   row.Text,
					Source:    "memory",
					Scope:     "shared",
				},
				docResults: 1,
			}
			continue
		}

		if item.docResults >= 2 {
			continue
		}
		if row.StartLine <= item.result.EndLine+4 {
			item.result.EndLine = max(item.result.EndLine, row.EndLine)
			item.result.Snippet = strings.TrimSpace(item.result.Snippet + "\n" + row.Text)
			if score > item.result.Score {
				item.result.Score = score
			}
			item.docResults++
			continue
		}
		if score > item.result.Score {
			item.result = store.MemorySearchResult{
				Path:      row.Path,
				StartLine: row.StartLine,
				EndLine:   row.EndLine,
				Score:     score,
				Snippet:   row.Text,
				Source:    "memory",
				Scope:     "shared",
			}
		}
		item.docResults++
	}

	results := make([]store.MemorySearchResult, 0, len(byPath))
	for _, item := range byPath {
		item.result.Snippet = strings.TrimSpace(item.result.Snippet)
		results = append(results, item.result)
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			if results[i].Path == results[j].Path {
				return results[i].StartLine < results[j].StartLine
			}
			return results[i].Path < results[j].Path
		}
		return results[i].Score > results[j].Score
	})
	if len(results) > maxResults {
		results = results[:maxResults]
	}
	return results
}

func scoreMemoryRow(query string, row scoredSearchRow) float64 {
	precise := normalizeBM25(row.PreciseBM25)
	trigram := normalizeBM25(row.TrigramBM25)
	coverage := clamp01(row.Coverage)
	fuzzy := clamp01(row.FuzzyScore)
	docRank := clamp01(row.DocumentRank)
	core := memoryCoreDocBoost(row.Path)

	base := precise*memoryFTSPreciseWeight + trigram*memoryFTSTrigramWeight
	base = base*0.70 + coverage*memoryCoverageWeight + fuzzy*memoryFuzzyWeight + docRank*memoryDocRankWeight + core*memoryCoreBoostWeight
	base += exactQueryBoost(query, row.Path, row.Text)
	return clamp01(base)
}

func exactQueryBoost(query, path, text string) float64 {
	q := normalizeMemorySearchInput(query)
	if q == "" {
		return 0
	}
	if strings.Contains(normalizeMemorySearchInput(text), q) {
		return 0.08
	}
	if strings.Contains(normalizeMemorySearchInput(path), q) {
		return 0.05
	}
	return 0
}

func memorySearchCoverage(queryTokens []string, text string) float64 {
	if len(queryTokens) == 0 {
		return 0
	}
	normalized := normalizeMemorySearchInput(text)
	if normalized == "" {
		return 0
	}

	hit := 0
	for _, token := range queryTokens {
		if token == "" {
			continue
		}
		if strings.Contains(normalized, token) {
			hit++
		}
	}
	return float64(hit) / float64(len(queryTokens))
}

func normalizeBM25(score float64) float64 {
	switch {
	case score == 0:
		return 0
	case score < 0:
		return 1 / (1 + -score)
	default:
		return 1 / (1 + score)
	}
}

func clamp01(v float64) float64 {
	switch {
	case math.IsNaN(v):
		return 0
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}

func memoryDocumentBoost(path string) float64 {
	boost := memoryCoreDocBoost(path)
	lower := strings.ToLower(strings.TrimSpace(path))
	switch {
	case lower == "memory.md", lower == "memory/memory.md":
		boost += 0.03
	case strings.Contains(lower, "/preferences"):
		boost += 0.02
	case strings.Contains(lower, "/profile"):
		boost += 0.02
	case strings.Contains(lower, "/project"):
		boost += 0.01
	}
	return boost
}

func memoryCoreDocBoost(path string) float64 {
	lower := strings.ToLower(strings.TrimSpace(path))
	switch {
	case lower == "memory.md", lower == "memory/memory.md":
		return 0.08
	case strings.Contains(lower, "/preferences"):
		return 0.06
	case strings.Contains(lower, "/profile"):
		return 0.06
	case strings.Contains(lower, "/project"):
		return 0.04
	default:
		return 0
	}
}

func buildPathInFilter(column string, candidates map[string]float64) (string, []any) {
	if len(candidates) == 0 {
		return "", nil
	}
	placeholders := make([]string, 0, len(candidates))
	args := make([]any, 0, len(candidates))
	for path := range candidates {
		placeholders = append(placeholders, "?")
		args = append(args, path)
	}
	return ` AND ` + column + ` IN (` + strings.Join(placeholders, ",") + `)`, args
}
