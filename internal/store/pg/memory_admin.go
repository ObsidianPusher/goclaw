package pg

import (
	"context"
	"fmt"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// ListAllDocumentsGlobal returns all documents across all agents (for admin overview).
func (s *PGMemoryStore) ListAllDocumentsGlobal(ctx context.Context) ([]store.DocumentInfo, error) {
	var whereClause string
	var args []any
	if !store.IsCrossTenant(ctx) {
		tid, err := requireTenantID(ctx)
		if err != nil {
			return nil, err
		}
		whereClause = "WHERE tenant_id = $1"
		args = []any{tid}
	}

	var rows []documentInfoRow
	if err := pkgSqlxDB.SelectContext(ctx, &rows,
		`WITH ranked AS (
			SELECT agent_id, path, hash, user_id, updated_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents `+whereClause+`
		)
		SELECT agent_id, path, hash, user_id, updated_at
		  FROM ranked
		 WHERE rn = 1
		 ORDER BY updated_at DESC`, args...); err != nil {
		return nil, err
	}
	result := make([]store.DocumentInfo, len(rows))
	for i := range rows {
		result[i] = rows[i].toDocumentInfo()
	}
	return result, nil
}

// ListAllDocuments returns all latest documents for an agent across the tenant.
func (s *PGMemoryStore) ListAllDocuments(ctx context.Context, agentID string) ([]store.DocumentInfo, error) {
	aid, err := parseUUID(agentID)
	if err != nil {
		return nil, fmt.Errorf("memory list all documents: %w", err)
	}
	tc, tcArgs, _, err := scopeClause(ctx, 2)
	if err != nil {
		return nil, err
	}

	var rows []documentInfoRow
	if err := pkgSqlxDB.SelectContext(ctx, &rows,
		`WITH ranked AS (
			SELECT agent_id, path, hash, user_id, updated_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE agent_id = $1`+tc+`
		)
		SELECT agent_id, path, hash, user_id, updated_at
		  FROM ranked
		 WHERE rn = 1
		 ORDER BY updated_at DESC`, append([]any{aid}, tcArgs...)...); err != nil {
		return nil, err
	}
	result := make([]store.DocumentInfo, len(rows))
	for i := range rows {
		result[i] = rows[i].toDocumentInfo()
	}
	return result, nil
}

// GetDocumentDetail returns full document info with chunk and embedding counts.
func (s *PGMemoryStore) GetDocumentDetail(ctx context.Context, agentID, userID, path string) (*store.DocumentDetail, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	q := `SELECT d.path, d.content, d.hash, d.user_id, d.created_at, d.updated_at,
			COUNT(c.id) AS chunk_count,
			COUNT(c.embedding) AS embedded_count
		 FROM memory_documents d
		 LEFT JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.tenant_id = $1 AND d.path = $2
		 GROUP BY d.id
		 ORDER BY d.updated_at DESC, d.created_at DESC, d.id DESC
		 LIMIT 1`
	args := []any{tid, path}

	var row documentDetailRow
	if err := pkgSqlxDB.GetContext(ctx, &row, q, args...); err != nil {
		return nil, err
	}
	detail := row.toDocumentDetail()
	return &detail, nil
}

// ListChunks returns chunks for a document identified by agent, user, and path.
func (s *PGMemoryStore) ListChunks(ctx context.Context, agentID, userID, path string) ([]store.ChunkInfo, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}

	q := `SELECT c.id, c.start_line, c.end_line,
			c.text AS text_preview,
			(c.embedding IS NOT NULL) AS has_embedding
		 FROM memory_chunks c
		 JOIN (
			SELECT id, path
			  FROM (
				SELECT id, path, updated_at, created_at,
				       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
				  FROM memory_documents
				 WHERE tenant_id = $1 AND path = $2
			)
			WHERE rn = 1
		 ) d ON c.document_id = d.id
		 ORDER BY c.start_line`
	args := []any{tid, path}

	var rows []chunkInfoRow
	if err := pkgSqlxDB.SelectContext(ctx, &rows, q, args...); err != nil {
		return nil, err
	}
	result := make([]store.ChunkInfo, len(rows))
	for i := range rows {
		result[i] = rows[i].toChunkInfo()
	}
	return result, nil
}
