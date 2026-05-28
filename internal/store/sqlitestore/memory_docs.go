//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/memory"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func (s *SQLiteMemoryStore) GetDocument(ctx context.Context, agentID, userID, path string) (string, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return "", err
	}
	var content string
	err = s.db.QueryRowContext(ctx,
		`SELECT content FROM memory_documents
		 WHERE tenant_id = ? AND path = ?
		 ORDER BY updated_at DESC, created_at DESC, id DESC
		 LIMIT 1`,
		tid.String(), path).Scan(&content)
	if err != nil {
		return "", err
	}
	return content, nil
}

func (s *SQLiteMemoryStore) PutDocument(ctx context.Context, agentID, userID, path, content string) error {
	hash := memory.ContentHash(content)
	id := uuid.Must(uuid.NewV7()).String()
	now := time.Now().UTC()
	tid := tenantIDForInsert(ctx).String()

	var uid *string
	if userID != "" {
		uid = &userID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM memory_documents WHERE tenant_id = ? AND path = ?", tid, path); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO memory_documents (id, agent_id, user_id, path, content, hash, tenant_id, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, agentID, uid, path, content, hash, tid, now,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteMemoryStore) DeleteDocument(ctx context.Context, agentID, userID, path string) error {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return err
	}
	var docID string
	if err := s.db.QueryRowContext(ctx,
		`SELECT id FROM memory_documents
		 WHERE tenant_id = ? AND path = ?
		 ORDER BY updated_at DESC, created_at DESC, id DESC
		 LIMIT 1`,
		tid.String(), path).Scan(&docID); err != nil {
		return fmt.Errorf("document not found: %s", path)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM memory_chunks_fts_precise WHERE document_id = ?", docID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM memory_chunks_fts_trigram WHERE document_id = ?", docID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM memory_documents WHERE tenant_id = ? AND id = ?", tid.String(), docID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("document not found: %s", path)
	}
	return tx.Commit()
}

func (s *SQLiteMemoryStore) ListDocuments(ctx context.Context, agentID, userID string) ([]store.DocumentInfo, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`WITH ranked AS (
			SELECT path, hash, user_id, updated_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE tenant_id = ?
		)
		SELECT path, hash, user_id, updated_at
		  FROM ranked
		 WHERE rn = 1
		 ORDER BY updated_at DESC`,
		tid.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []store.DocumentInfo
	for rows.Next() {
		var path, hash string
		var uid *string
		var updatedAt sqliteTime
		if err := rows.Scan(&path, &hash, &uid, &updatedAt); err != nil {
			continue
		}
		result = append(result, scanDocumentRow(path, hash, uid, updatedAt))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// IndexDocument chunks a document and stores chunks (without embeddings in SQLite).
func (s *SQLiteMemoryStore) IndexDocument(ctx context.Context, agentID, userID, path string) error {
	content, err := s.GetDocument(ctx, agentID, userID, path)
	if err != nil {
		return err
	}

	// Get document ID
	tid, err := requireTenantID(ctx)
	if err != nil {
		return err
	}
	var docID string
	err = s.db.QueryRowContext(ctx,
		`SELECT id FROM memory_documents
		 WHERE tenant_id = ? AND path = ?
		 ORDER BY updated_at DESC, created_at DESC, id DESC
		 LIMIT 1`,
		tid.String(), path).Scan(&docID)
	if err != nil {
		return err
	}

	// Delete old chunks
	if _, delErr := s.db.ExecContext(ctx, "DELETE FROM memory_chunks WHERE document_id = ?", docID); delErr != nil {
		return fmt.Errorf("delete old chunks: %w", delErr)
	}

	// Resolve chunk config: per-agent override → global default
	chunkLen, chunkOverlap := s.chunkConfig()
	if rc := store.RunContextFromCtx(ctx); rc != nil && rc.MemoryCfg != nil {
		if rc.MemoryCfg.MaxChunkLen > 0 {
			chunkLen = rc.MemoryCfg.MaxChunkLen
		}
		if rc.MemoryCfg.ChunkOverlap > 0 {
			chunkOverlap = rc.MemoryCfg.ChunkOverlap
		}
	}

	chunks := memory.ChunkText(content, chunkLen, chunkOverlap)
	tenantID := tid.String()
	var uid *string
	if userID != "" {
		uid = &userID
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_chunks WHERE document_id = ?`, docID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_chunks_fts_precise WHERE document_id = ?`, docID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_chunks_fts_trigram WHERE document_id = ?`, docID); err != nil {
		return err
	}
	if len(chunks) == 0 {
		return tx.Commit()
	}

	for _, tc := range chunks {
		hash := memory.ContentHash(tc.Text)
		chunkID := uuid.Must(uuid.NewV7()).String()
		now := time.Now().UTC()

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO memory_chunks (id, agent_id, document_id, user_id, path, start_line, end_line, hash, text, tenant_id, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT DO NOTHING`,
			chunkID, agentID, docID, uid, path, tc.StartLine, tc.EndLine, hash, tc.Text, tenantID, now,
		); err != nil {
			return fmt.Errorf("insert memory chunk: %w", err)
		}
	}
	if err := syncMemoryFTSChunks(ctx, tx, docID, tenantID, agentID, uid, path, chunks); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteMemoryStore) IndexAll(ctx context.Context, agentID, userID string) error {
	docs, err := s.ListDocuments(ctx, agentID, userID)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err := s.IndexDocument(ctx, agentID, doc.UserID, doc.Path); err != nil {
			return err
		}
	}
	return nil
}

// ListAllDocumentsGlobal returns all documents across all agents (admin overview).
func (s *SQLiteMemoryStore) ListAllDocumentsGlobal(ctx context.Context) ([]store.DocumentInfo, error) {
	var q string
	var args []any

	if !store.IsCrossTenant(ctx) {
		tid, err := requireTenantID(ctx)
		if err != nil {
			return nil, err
		}
		q = `WITH ranked AS (
				SELECT agent_id, path, hash, user_id, updated_at,
				       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
				  FROM memory_documents
				 WHERE tenant_id = ?
			)
			SELECT agent_id, path, hash, user_id, updated_at
			  FROM ranked
			 WHERE rn = 1
			 ORDER BY updated_at DESC`
		args = []any{tid.String()}
	} else {
		q = `WITH ranked AS (
				SELECT agent_id, path, hash, user_id, updated_at,
				       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
				  FROM memory_documents
			)
			SELECT agent_id, path, hash, user_id, updated_at
			  FROM ranked
			 WHERE rn = 1
			 ORDER BY updated_at DESC`
	}

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []store.DocumentInfo
	for rows.Next() {
		var agentID, path, hash string
		var uid *string
		var updatedAt sqliteTime
		if err := rows.Scan(&agentID, &path, &hash, &uid, &updatedAt); err != nil {
			continue
		}
		info := scanDocumentRow(path, hash, uid, updatedAt)
		info.AgentID = agentID
		result = append(result, info)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ListAllDocuments returns all documents visible in the current tenant.
func (s *SQLiteMemoryStore) ListAllDocuments(ctx context.Context, agentID string) ([]store.DocumentInfo, error) {
	_ = agentID
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`WITH ranked AS (
			SELECT agent_id, path, hash, user_id, updated_at,
			       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
			  FROM memory_documents
			 WHERE tenant_id = ?
		)
		SELECT agent_id, path, hash, user_id, updated_at
		  FROM ranked
		 WHERE rn = 1
		 ORDER BY updated_at DESC`,
		tid.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []store.DocumentInfo
	for rows.Next() {
		var aID, path, hash string
		var uid *string
		var updatedAt sqliteTime
		if err := rows.Scan(&aID, &path, &hash, &uid, &updatedAt); err != nil {
			continue
		}
		info := scanDocumentRow(path, hash, uid, updatedAt)
		info.AgentID = aID
		result = append(result, info)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// GetDocumentDetail returns full document info with chunk count.
// EmbeddedCount is always 0 (no embedding column in SQLite).
func (s *SQLiteMemoryStore) GetDocumentDetail(ctx context.Context, agentID, userID, path string) (*store.DocumentDetail, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := `SELECT d.path, d.content, d.hash, d.user_id, d.created_at, d.updated_at,
			COUNT(c.id) AS chunk_count
		 FROM memory_documents d
		 LEFT JOIN memory_chunks c ON c.document_id = d.id
		 WHERE d.tenant_id = ? AND d.path = ?
		 GROUP BY d.id
		 ORDER BY d.updated_at DESC, d.created_at DESC, d.id DESC
		 LIMIT 1`
	var detail store.DocumentDetail
	var uid *string
	var createdAt, updatedAt sqliteTime
	err = s.db.QueryRowContext(ctx, q, tid.String(), path).Scan(
		&detail.Path, &detail.Content, &detail.Hash, &uid,
		&createdAt, &updatedAt, &detail.ChunkCount,
	)
	if err != nil {
		return nil, err
	}
	if uid != nil {
		detail.UserID = *uid
	}
	detail.CreatedAt = createdAt.Time.UnixMilli()
	detail.UpdatedAt = updatedAt.Time.UnixMilli()
	// EmbeddedCount always 0 — no embedding column in SQLite
	return &detail, nil
}

// ListChunks returns chunks for a document identified by tenant and path.
func (s *SQLiteMemoryStore) ListChunks(ctx context.Context, agentID, userID, path string) ([]store.ChunkInfo, error) {
	tid, err := requireTenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := `SELECT c.id, c.start_line, c.end_line, c.text
			FROM memory_chunks c
			JOIN (
				SELECT id, path
				  FROM (
					SELECT id, path, updated_at, created_at,
					       ROW_NUMBER() OVER (PARTITION BY path ORDER BY updated_at DESC, created_at DESC, id DESC) AS rn
					  FROM memory_documents
					 WHERE tenant_id = ? AND path = ?
				)
				WHERE rn = 1
			) d ON c.document_id = d.id
			ORDER BY c.start_line`
	rows, err := s.db.QueryContext(ctx, q, tid.String(), path)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []store.ChunkInfo
	for rows.Next() {
		var ci store.ChunkInfo
		if err := rows.Scan(&ci.ID, &ci.StartLine, &ci.EndLine, &ci.TextPreview); err != nil {
			continue
		}
		// HasEmbedding always false — no embedding column in SQLite
		result = append(result, ci)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
