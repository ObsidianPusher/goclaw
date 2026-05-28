//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// Search performs fuzzy text search over the latest memory document for each
// path in the current tenant. Ranking is computed in Go for consistent
// behaviour across SQLite and Postgres.
func (s *SQLiteMemoryStore) Search(ctx context.Context, query string, agentID, userID string, opts store.MemorySearchOptions) ([]store.MemorySearchResult, error) {
	query = strings.TrimSpace(query)
	maxResults := opts.MaxResults
	if maxResults <= 0 {
		maxResults = s.cfg.MaxResults
	}
	if maxResults <= 0 {
		maxResults = 5
	}

	var (
		rows []scoredSearchRow
		err  error
	)
	if utf8.RuneCountInString(query) < 3 {
		rows, err = s.searchWithLike(ctx, query, opts.PathPrefix)
	} else {
		rows, err = s.ftsSearchRows(ctx, query, opts.PathPrefix)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			rows, err = s.searchWithLike(ctx, query, opts.PathPrefix)
			if err != nil {
				return nil, err
			}
			if len(rows) == 0 {
				rows, err = s.fuzzySearchRows(ctx, opts.PathPrefix)
			}
		}
	}
	if err != nil {
		return nil, err
	}

	results := make([]store.MemorySearchResult, 0, len(rows))
	for _, row := range rows {
		goScore := store.MemoryFuzzyScore(query, row.Path, row.Text)
		score := mixSearchScores(goScore, row.BM25)
		if score <= 0 {
			continue
		}
		result := store.MemorySearchResult{
			Path:      row.Path,
			StartLine: row.StartLine,
			EndLine:   row.EndLine,
			Score:     score,
			Snippet:   row.Text,
			Source:    "memory",
			Scope:     "shared",
		}
		if opts.MinScore > 0 && result.Score < opts.MinScore {
			continue
		}
		results = append(results, result)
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
	BM25 float64
}

func (s *SQLiteMemoryStore) ftsSearchRows(ctx context.Context, query, pathPrefix string) ([]scoredSearchRow, error) {
	ftsQuery := buildFTSQuery(query)
	if ftsQuery == "" {
		return nil, nil
	}

	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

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
		 GROUP BY path, start_line, end_line, text
		 ORDER BY bm25 ASC
		 LIMIT 200
	`, tid.String(), ftsQuery, tid.String(), ftsQuery)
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
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteMemoryStore) searchWithLike(ctx context.Context, query, pathPrefix string) ([]scoredSearchRow, error) {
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
			 WHERE 1=1`)
	q.WriteString(` AND tenant_id = ?`)
	if pathPrefix != "" {
		q.WriteString(` AND LOWER(path) LIKE ? ESCAPE '\'`)
	}
	q.WriteString(`
		)
		SELECT d.path, c.start_line, c.end_line, c.text
		  FROM ranked_docs d
		  JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.rn = 1
		   AND (LOWER(d.path) LIKE ? ESCAPE '\' OR LOWER(c.text) LIKE ? ESCAPE '\')`)
	q.WriteString(` ORDER BY d.updated_at DESC, c.start_line ASC LIMIT 200`)

	args := []any{tid.String()}
	if pathPrefix != "" {
		args = append(args, escapeLikePattern(strings.ToLower(strings.TrimSpace(pathPrefix)))+"%")
	}
	args = append(args, pattern, pattern)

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
		row.BM25 = 0
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteMemoryStore) fuzzySearchRows(ctx context.Context, pathPrefix string) ([]scoredSearchRow, error) {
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
			 WHERE 1=1`)
	q.WriteString(` AND tenant_id = ?`)
	if pathPrefix != "" {
		q.WriteString(` AND LOWER(path) LIKE ? ESCAPE '\'`)
	}
	q.WriteString(`
		)
		SELECT d.path, c.start_line, c.end_line, c.text
		  FROM ranked_docs d
		  JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.rn = 1
		 ORDER BY d.updated_at DESC, c.start_line ASC`)

	args := []any{tid.String()}
	if pathPrefix != "" {
		args = append(args, escapeLikePattern(strings.ToLower(strings.TrimSpace(pathPrefix)))+"%")
	}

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
		row.BM25 = 0
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func mixSearchScores(goScore, bm25 float64) float64 {
	normalizedBM25 := normalizeBM25(bm25)
	return 0.7*goScore + 0.3*normalizedBM25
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
