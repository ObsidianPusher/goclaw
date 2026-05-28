//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nextlevelbuilder/goclaw/internal/memory"
)

type memoryFTSExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func syncMemoryFTSChunks(ctx context.Context, exec memoryFTSExecutor, documentID, tenantID, agentID string, userID *string, path string, chunks []memory.TextChunk) error {
	if documentID == "" {
		return nil
	}
	if _, err := exec.ExecContext(ctx, `DELETE FROM memory_chunks_fts_precise WHERE document_id = ?`, documentID); err != nil {
		return err
	}
	if _, err := exec.ExecContext(ctx, `DELETE FROM memory_chunks_fts_trigram WHERE document_id = ?`, documentID); err != nil {
		return err
	}
	for _, chunk := range chunks {
		if _, err := exec.ExecContext(ctx,
			`INSERT INTO memory_chunks_fts_precise (
				tenant_id, agent_id, user_id, document_id, chunk_id, path, text, start_line, end_line
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tenantID, agentID, userID, documentID, memory.ContentHash(fmt.Sprintf("%s:%d:%d:%s", documentID, chunk.StartLine, chunk.EndLine, chunk.Text)),
			path, chunk.Text, chunk.StartLine, chunk.EndLine,
		); err != nil {
			return err
		}
		if _, err := exec.ExecContext(ctx,
			`INSERT INTO memory_chunks_fts_trigram (
				tenant_id, agent_id, user_id, document_id, chunk_id, path, text, start_line, end_line
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tenantID, agentID, userID, documentID, memory.ContentHash(fmt.Sprintf("%s:%d:%d:%s", documentID, chunk.StartLine, chunk.EndLine, chunk.Text)),
			path, chunk.Text, chunk.StartLine, chunk.EndLine,
		); err != nil {
			return err
		}
	}
	return nil
}

func rebuildMemoryFTSIndex(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_chunks_fts_precise`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_chunks_fts_trigram`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO memory_chunks_fts_precise (
			tenant_id, agent_id, user_id, document_id, chunk_id, path, text, start_line, end_line
		)
		SELECT
			c.tenant_id, c.agent_id, c.user_id, c.document_id, c.id, c.path, c.text, c.start_line, c.end_line
		  FROM memory_chunks c
		  JOIN memory_documents d ON d.id = c.document_id
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO memory_chunks_fts_trigram (
			tenant_id, agent_id, user_id, document_id, chunk_id, path, text, start_line, end_line
		)
		SELECT
			c.tenant_id, c.agent_id, c.user_id, c.document_id, c.id, c.path, c.text, c.start_line, c.end_line
		  FROM memory_chunks c
		  JOIN memory_documents d ON d.id = c.document_id
	`); err != nil {
		return err
	}
	return tx.Commit()
}
