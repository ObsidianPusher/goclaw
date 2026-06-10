//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

const (
	memoryCandidateDocLimit = 24
	memoryChunkFetchLimit   = 160
)

// Search performs staged search over the latest memory document for each path
// in the current tenant. SQLite stays FTS-first, but adds route selection,
// document candidate narrowing, and per-document result compression.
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

	route := classifyMemoryQueryRoute(query)
	candidates, err := s.documentCandidates(ctx, query, opts.PathPrefix, route, memoryCandidateDocLimit)
	if err != nil {
		return nil, err
	}

	rows, err := s.searchRows(ctx, query, opts.PathPrefix, candidates, route)
	if err != nil {
		return nil, err
	}

	results := scoreAndCompressMemoryResults(query, rows, opts.MinScore, maxResults)
	return results, nil
}

type memoryQueryRoute string

const (
	memoryRouteShort   memoryQueryRoute = "short"
	memoryRouteEntity  memoryQueryRoute = "entity"
	memoryRouteRecent  memoryQueryRoute = "recent"
	memoryRoutePath    memoryQueryRoute = "path"
	memoryRouteGeneral memoryQueryRoute = "general"
)

type fuzzySearchRow struct {
	Path      string
	StartLine int
	EndLine   int
	Text      string
}

type scoredSearchRow struct {
	fuzzySearchRow
	BM25         float64
	DocumentRank float64
	MatchSource  string
}

func classifyMemoryQueryRoute(query string) memoryQueryRoute {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return memoryRouteGeneral
	}
	if utf8.RuneCountInString(q) <= 2 {
		return memoryRouteShort
	}
	if strings.Contains(q, "/") || strings.Contains(q, ".md") || strings.Contains(q, ".json") || strings.Contains(q, ".yaml") || strings.Contains(q, ".toml") {
		return memoryRoutePath
	}
	for _, token := range []string{"最近", "刚刚", "今天", "昨天", "上次", "latest", "recent"} {
		if strings.Contains(q, token) {
			return memoryRouteRecent
		}
	}
	for _, token := range []string{"谁", "成员", "负责人", "owner", "project", "preference", "profile", "memory"} {
		if strings.Contains(q, token) {
			return memoryRouteEntity
		}
	}
	return memoryRouteGeneral
}

func (s *SQLiteMemoryStore) documentCandidates(ctx context.Context, query, pathPrefix string, route memoryQueryRoute, limit int) (map[string]float64, error) {
	if limit <= 0 {
		limit = memoryCandidateDocLimit
	}

	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}
	pattern := "%" + escapeLikePattern(strings.ToLower(strings.TrimSpace(query))) + "%"
	pathPattern := pattern
	if pathPrefix != "" {
		pathPattern = escapeLikePattern(strings.ToLower(strings.TrimSpace(pathPrefix))) + "%"
	}

	var q strings.Builder
	q.WriteString(`
		WITH ranked_docs AS (
			SELECT id, path, content, updated_at, created_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE tenant_id = ?`)
	if pathPrefix != "" {
		q.WriteString(` AND LOWER(path) LIKE ? ESCAPE '\'`)
	}
	q.WriteString(`
		)
		SELECT path, content
		  FROM ranked_docs
		 WHERE rn = 1`)

	args := []any{tid.String()}
	if pathPrefix != "" {
		args = append(args, pathPattern)
	}

	switch route {
	case memoryRouteShort:
		q.WriteString(` AND LOWER(path) LIKE ? ESCAPE '\'`)
		args = append(args, pattern)
	case memoryRoutePath:
		q.WriteString(` AND (LOWER(path) LIKE ? ESCAPE '\' OR LOWER(content) LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	default:
		q.WriteString(` AND (LOWER(path) LIKE ? ESCAPE '\' OR LOWER(content) LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}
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
	var ranked []candidate
	for rows.Next() {
		var path, content string
		if err := rows.Scan(&path, &content); err != nil {
			continue
		}
		score := store.MemoryFuzzyScore(query, path, content)
		score += memoryDocumentBoost(path, route)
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

func (s *SQLiteMemoryStore) searchRows(ctx context.Context, query, pathPrefix string, candidates map[string]float64, route memoryQueryRoute) ([]scoredSearchRow, error) {
	switch route {
	case memoryRouteShort:
		return s.searchWithLike(ctx, query, pathPrefix, candidates)
	case memoryRoutePath:
		rows, err := s.searchWithLike(ctx, query, pathPrefix, candidates)
		if err != nil || len(rows) > 0 {
			return rows, err
		}
		return s.ftsSearchRows(ctx, query, pathPrefix, candidates)
	default:
		rows, err := s.ftsSearchRows(ctx, query, pathPrefix, candidates)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			return rows, nil
		}
		rows, err = s.searchWithLike(ctx, query, pathPrefix, candidates)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			return rows, nil
		}
		return s.fuzzySearchRows(ctx, pathPrefix, candidates)
	}
}

func (s *SQLiteMemoryStore) ftsSearchRows(ctx context.Context, query, pathPrefix string, candidates map[string]float64) ([]scoredSearchRow, error) {
	ftsQuery := buildFTSQuery(query)
	if ftsQuery == "" {
		return nil, nil
	}

	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var (
		filterSQL string
		args      []any
	)
	args = append(args, tid.String(), ftsQuery, tid.String(), ftsQuery)
	filterSQL, filterArgs := buildPathFilter("path", candidates, 5)
	args = append(args, filterArgs...)

	rows, err := s.db.QueryContext(ctx, `
		WITH candidates AS (
			SELECT path, start_line, end_line, text, bm25(memory_chunks_fts_precise) AS score
			  FROM memory_chunks_fts_precise
			 WHERE tenant_id = ? AND memory_chunks_fts_precise MATCH ?
			UNION ALL
			SELECT path, start_line, end_line, text, bm25(memory_chunks_fts_trigram) AS score
			  FROM memory_chunks_fts_trigram
			 WHERE tenant_id = ? AND memory_chunks_fts_trigram MATCH ?
		)
		SELECT path, start_line, end_line, text, MIN(score) AS bm25
		  FROM candidates
		 WHERE 1=1 `+filterSQL+`
		 GROUP BY path, start_line, end_line, text
		 ORDER BY bm25 ASC
		 LIMIT ?`,
		append(args, memoryChunkFetchLimit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []scoredSearchRow
	for rows.Next() {
		var row scoredSearchRow
		if err := rows.Scan(&row.Path, &row.StartLine, &row.EndLine, &row.Text, &row.BM25); err != nil {
			continue
		}
		row.DocumentRank = candidates[row.Path]
		row.MatchSource = "fts"
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteMemoryStore) searchWithLike(ctx context.Context, query, pathPrefix string, candidates map[string]float64) ([]scoredSearchRow, error) {
	normalized := strings.ToLower(strings.TrimSpace(query))
	if normalized == "" {
		return nil, nil
	}
	pattern := "%" + escapeLikePattern(normalized) + "%"

	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var q strings.Builder
	q.WriteString(`
		WITH ranked_docs AS (
			SELECT id, path, updated_at, created_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE tenant_id = ?`)
	args := []any{tid.String()}
	if pathPrefix != "" {
		q.WriteString(` AND LOWER(path) LIKE ? ESCAPE '\'`)
		args = append(args, escapeLikePattern(strings.ToLower(strings.TrimSpace(pathPrefix)))+"%")
	}
	q.WriteString(`
		)
		SELECT d.path, c.start_line, c.end_line, c.text
		  FROM ranked_docs d
		  JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.rn = 1
		   AND (LOWER(d.path) LIKE ? ESCAPE '\' OR LOWER(c.text) LIKE ? ESCAPE '\')`)
	args = append(args, pattern, pattern)
	filterSQL, filterArgs := buildPathFilter("d.path", candidates, len(args)+1)
	q.WriteString(filterSQL)
	args = append(args, filterArgs...)
	q.WriteString(` ORDER BY d.updated_at DESC, c.start_line ASC LIMIT ?`)
	args = append(args, memoryChunkFetchLimit)

	rows, err := s.db.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []scoredSearchRow
	for rows.Next() {
		var row scoredSearchRow
		if err := rows.Scan(&row.Path, &row.StartLine, &row.EndLine, &row.Text); err != nil {
			continue
		}
		row.DocumentRank = candidates[row.Path]
		row.MatchSource = "like"
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteMemoryStore) fuzzySearchRows(ctx context.Context, pathPrefix string, candidates map[string]float64) ([]scoredSearchRow, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var q strings.Builder
	q.WriteString(`
		WITH ranked_docs AS (
			SELECT id, path, updated_at, created_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE tenant_id = ?`)
	args := []any{tid.String()}
	if pathPrefix != "" {
		q.WriteString(` AND LOWER(path) LIKE ? ESCAPE '\'`)
		args = append(args, escapeLikePattern(strings.ToLower(strings.TrimSpace(pathPrefix)))+"%")
	}
	q.WriteString(`
		)
		SELECT d.path, c.start_line, c.end_line, c.text
		  FROM ranked_docs d
		  JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.rn = 1`)
	filterSQL, filterArgs := buildPathFilter("d.path", candidates, len(args)+1)
	q.WriteString(filterSQL)
	args = append(args, filterArgs...)
	q.WriteString(` ORDER BY d.updated_at DESC, c.start_line ASC LIMIT ?`)
	args = append(args, memoryChunkFetchLimit)

	rows, err := s.db.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []scoredSearchRow
	for rows.Next() {
		var row scoredSearchRow
		if err := rows.Scan(&row.Path, &row.StartLine, &row.EndLine, &row.Text); err != nil {
			continue
		}
		row.DocumentRank = candidates[row.Path]
		row.MatchSource = "fuzzy"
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
		goScore := store.MemoryFuzzyScore(query, row.Path, row.Text)
		score := mixSearchScores(goScore, row.BM25)
		score = score*0.78 + row.DocumentRank*0.22 + memoryCoreDocBoost(row.Path)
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

func mixSearchScores(goScore, bm25 float64) float64 {
	normalizedBM25 := normalizeBM25(bm25)
	return 0.68*goScore + 0.32*normalizedBM25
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

func buildFTSQuery(query string) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return ""
	}
	q = strings.ReplaceAll(q, `"`, `""`)
	return `"` + q + `"`
}

func escapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func buildPathFilter(column string, candidates map[string]float64, startIndex int) (string, []any) {
	if len(candidates) == 0 {
		return "", nil
	}
	placeholders := make([]string, 0, len(candidates))
	args := make([]any, 0, len(candidates))
	idx := startIndex
	for path := range candidates {
		placeholders = append(placeholders, "?")
		args = append(args, path)
		idx++
	}
	_ = startIndex
	return ` AND ` + column + ` IN (` + strings.Join(placeholders, ",") + `)`, args
}

func memoryDocumentBoost(path string, route memoryQueryRoute) float64 {
	boost := memoryCoreDocBoost(path)
	switch route {
	case memoryRouteRecent:
		boost += 0.02
	case memoryRoutePath:
		boost += 0.05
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
