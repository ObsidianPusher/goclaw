package pg

import (
	"context"
	"sort"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// Search performs fuzzy text search over the latest memory document for each
// path in the current tenant. The ranking is computed in Go so SQLite and PG
// return the same top matches.
func (s *PGMemoryStore) Search(ctx context.Context, query string, agentID, userID string, opts store.MemorySearchOptions) ([]store.MemorySearchResult, error) {
	maxResults := opts.MaxResults
	if maxResults <= 0 {
		maxResults = s.cfg.MaxResults
	}
	if maxResults <= 0 {
		maxResults = 5
	}

	rows, err := s.fuzzySearchRows(ctx, opts.PathPrefix)
	if err != nil {
		return nil, err
	}

	results := make([]store.MemorySearchResult, 0, len(rows))
	for _, row := range rows {
		score := store.MemoryFuzzyScore(query, row.Path, row.Text)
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

// scoredChunk keeps compatibility with the historical PG scan-row tests while
// the live memory_search implementation now uses fuzzySearchRow directly.
type scoredChunk struct {
	Path      string
	StartLine int
	EndLine   int
	Text      string
	Score     float64
	UserID    *string
}

func hybridMerge(fts, vec []scoredChunk, textWeight, vectorWeight float64, currentUserID string) []store.MemorySearchResult {
	type key struct {
		Path      string
		StartLine int
	}

	merged := make(map[key]*store.MemorySearchResult)

	add := func(src scoredChunk, weight float64, scope string, boost float64) {
		k := key{Path: src.Path, StartLine: src.StartLine}
		score := src.Score * weight * boost
		if existing, ok := merged[k]; ok {
			existing.Score += score
			if scope == "personal" {
				existing.Scope = "personal"
				existing.Snippet = src.Text
			}
			return
		}
		merged[k] = &store.MemorySearchResult{
			Path:      src.Path,
			StartLine: src.StartLine,
			EndLine:   src.EndLine,
			Score:     score,
			Snippet:   src.Text,
			Source:    "memory",
			Scope:     scope,
		}
	}

	for _, r := range fts {
		scope := "global"
		boost := 1.0
		if r.UserID != nil && *r.UserID != "" {
			scope = "personal"
			if currentUserID == "" || *r.UserID == currentUserID {
				boost = 1.2
			}
		}
		add(r, textWeight, scope, boost)
	}
	for _, r := range vec {
		scope := "global"
		boost := 1.0
		if r.UserID != nil && *r.UserID != "" {
			scope = "personal"
			if currentUserID == "" || *r.UserID == currentUserID {
				boost = 1.2
			}
		}
		add(r, vectorWeight, scope, boost)
	}

	results := make([]store.MemorySearchResult, 0, len(merged))
	for _, r := range merged {
		results = append(results, *r)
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

	return results
}

func (s *PGMemoryStore) fuzzySearchRows(ctx context.Context, pathPrefix string) ([]fuzzySearchRow, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	var where strings.Builder
	var args []any
	where.WriteString(" WHERE d.tenant_id = $1")
	args = append(args, tid)
	if pathPrefix != "" {
		where.WriteString(" AND d.path LIKE $2 || '%%'")
		args = append(args, pathPrefix)
	}

	q := `
		WITH ranked_docs AS (
			SELECT d.id, d.path, d.updated_at, d.created_at,
			       ROW_NUMBER() OVER (PARTITION BY d.path ORDER BY d.updated_at DESC, d.created_at DESC, d.id DESC) AS rn
			  FROM memory_documents d
		` + where.String() + `
		)
		SELECT d.path, c.start_line, c.end_line, c.text
		  FROM ranked_docs d
		  JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.rn = 1
		 ORDER BY d.updated_at DESC, c.start_line ASC`

	var rows []struct {
		Path      string `db:"path"`
		StartLine int    `db:"start_line"`
		EndLine   int    `db:"end_line"`
		Text      string `db:"text"`
	}
	if err := pkgSqlxDB.SelectContext(ctx, &rows, q, args...); err != nil {
		return nil, err
	}
	out := make([]fuzzySearchRow, len(rows))
	for i := range rows {
		out[i] = fuzzySearchRow{
			Path:      rows[i].Path,
			StartLine: rows[i].StartLine,
			EndLine:   rows[i].EndLine,
			Text:      rows[i].Text,
		}
	}
	return out, nil
}
