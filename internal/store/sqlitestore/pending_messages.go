//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// SQLitePendingMessageStore implements store.PendingMessageStore backed by SQLite.
type SQLitePendingMessageStore struct {
	db *sql.DB
}

func NewSQLitePendingMessageStore(db *sql.DB) *SQLitePendingMessageStore {
	return &SQLitePendingMessageStore{db: db}
}

func (s *SQLitePendingMessageStore) AppendBatch(ctx context.Context, msgs []store.PendingMessage) error {
	if len(msgs) == 0 {
		return nil
	}

	const cols = 11
	placeholders := make([]string, len(msgs))
	args := make([]any, 0, len(msgs)*cols)
	now := time.Now()
	tid := tenantIDForInsert(ctx)

	for i := range msgs {
		if msgs[i].ID == uuid.Nil {
			msgs[i].ID = uuid.Must(uuid.NewV7())
		}
		placeholders[i] = "(?,?,?,?,?,?,?,?,?,?,?)"
		args = append(args, msgs[i].ID, msgs[i].ChannelName, msgs[i].HistoryKey,
			msgs[i].Sender, msgs[i].SenderID, msgs[i].Body, msgs[i].PlatformMsgID, msgs[i].IsSummary, now, now, tid)
	}

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO channel_pending_messages (id, channel_name, history_key, sender, sender_id, body, platform_msg_id, is_summary, created_at, updated_at, tenant_id)
		 VALUES `+strings.Join(placeholders, ","),
		args...,
	)
	return err
}

func (s *SQLitePendingMessageStore) ListByKey(ctx context.Context, channelName, historyKey string) ([]store.PendingMessage, error) {
	tClause, tArgs, err := scopeClause(ctx)
	if err != nil {
		return nil, err
	}
	args := append([]any{channelName, historyKey}, tArgs...)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, channel_name, history_key, sender, sender_id, body, platform_msg_id, is_summary, created_at, updated_at
		 FROM channel_pending_messages
		 WHERE channel_name = ? AND history_key = ?`+tClause+`
		 ORDER BY created_at ASC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []store.PendingMessage
	for rows.Next() {
		var m store.PendingMessage
		createdAt, updatedAt := scanTimePair()
		if err := rows.Scan(&m.ID, &m.ChannelName, &m.HistoryKey, &m.Sender, &m.SenderID, &m.Body, &m.PlatformMsgID, &m.IsSummary, createdAt, updatedAt); err != nil {
			return nil, err
		}
		m.CreatedAt = createdAt.Time
		m.UpdatedAt = updatedAt.Time
		result = append(result, m)
	}
	return result, rows.Err()
}

func (s *SQLitePendingMessageStore) DeleteByKey(ctx context.Context, channelName, historyKey string) error {
	tClause, tArgs, err := scopeClause(ctx)
	if err != nil {
		return err
	}
	args := append([]any{channelName, historyKey}, tArgs...)
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM channel_pending_messages WHERE channel_name = ? AND history_key = ?`+tClause,
		args...,
	)
	return err
}

func (s *SQLitePendingMessageStore) Compact(ctx context.Context, deleteIDs []uuid.UUID, summary *store.PendingMessage) error {
	if len(deleteIDs) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin compact tx: %w", err)
	}
	defer tx.Rollback()

	placeholders := make([]string, len(deleteIDs))
	args := make([]any, len(deleteIDs))
	for i, id := range deleteIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	res, err := tx.ExecContext(ctx,
		fmt.Sprintf("DELETE FROM channel_pending_messages WHERE id IN (%s)", strings.Join(placeholders, ",")),
		args...,
	)
	if err != nil {
		return fmt.Errorf("compact delete: %w", err)
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil
	}

	if summary.ID == uuid.Nil {
		summary.ID = uuid.Must(uuid.NewV7())
	}
	now := time.Now()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO channel_pending_messages (id, channel_name, history_key, sender, sender_id, body, platform_msg_id, is_summary, created_at, updated_at, tenant_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		summary.ID, summary.ChannelName, summary.HistoryKey, summary.Sender, summary.SenderID, summary.Body, summary.PlatformMsgID, true, now, now, tenantIDForInsert(ctx),
	)
	if err != nil {
		return fmt.Errorf("compact insert summary: %w", err)
	}

	return tx.Commit()
}

func (s *SQLitePendingMessageStore) DeleteStale(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	tid := tenantIDForInsert(ctx)
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM channel_pending_messages WHERE updated_at < ? AND tenant_id = ?`,
		cutoff, tid,
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *SQLitePendingMessageStore) ListGroups(ctx context.Context) ([]store.PendingMessageGroup, error) {
	tClause, tArgs, err := scopeClause(ctx)
	if err != nil {
		return nil, err
	}
	q := `WITH filtered AS (
			SELECT channel_name, history_key, is_summary, created_at
			FROM channel_pending_messages
			WHERE 1=1` + tClause + `
		),
		summary_stats AS (
			SELECT channel_name,
			       history_key,
			       MAX(CASE WHEN is_summary THEN created_at END) AS last_summary_at,
			       MAX(CASE WHEN is_summary THEN 1 ELSE 0 END) AS has_any_summary
			FROM filtered
			GROUP BY channel_name, history_key
		)
		SELECT f.channel_name,
		       f.history_key,
		       COUNT(*) AS message_count,
		       CASE
		           WHEN ss.has_any_summary = 1
		                AND SUM(CASE WHEN NOT f.is_summary AND f.created_at > COALESCE(ss.last_summary_at, '') THEN 1 ELSE 0 END) = 0
		           THEN 1
		           ELSE 0
		       END AS has_summary,
		       MAX(f.created_at) AS last_activity
		FROM filtered f
		JOIN summary_stats ss
		  ON ss.channel_name = f.channel_name
		 AND ss.history_key = f.history_key
		GROUP BY f.channel_name, f.history_key, ss.last_summary_at, ss.has_any_summary
		ORDER BY last_activity DESC`

	rows, err := s.db.QueryContext(ctx, q, tArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []store.PendingMessageGroup
	for rows.Next() {
		var g store.PendingMessageGroup
		if err := rows.Scan(&g.ChannelName, &g.HistoryKey, &g.MessageCount, &g.HasSummary, &g.LastActivity); err != nil {
			return nil, err
		}
		result = append(result, g)
	}
	return result, rows.Err()
}

func (s *SQLitePendingMessageStore) CountAll(ctx context.Context) (int64, error) {
	tClause, tArgs, err := scopeClause(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM channel_pending_messages WHERE 1=1`+tClause,
		tArgs...,
	).Scan(&count)
	return count, err
}

func (s *SQLitePendingMessageStore) CountByKey(ctx context.Context, channelName, historyKey string) (int, error) {
	tClause, tArgs, err := scopeClause(ctx)
	if err != nil {
		return 0, err
	}
	args := append([]any{channelName, historyKey}, tArgs...)
	var count int
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM channel_pending_messages WHERE channel_name = ? AND history_key = ?`+tClause,
		args...,
	).Scan(&count)
	return count, err
}

func (s *SQLitePendingMessageStore) ResolveGroupTitles(ctx context.Context, groups []store.PendingMessageGroup) (map[string]string, error) {
	if len(groups) == 0 {
		return nil, nil
	}

	valueRows := make([]string, 0, len(groups))
	args := make([]any, 0, len(groups)*3)
	for _, g := range groups {
		valueRows = append(valueRows, "(?, ?, ?)")
		args = append(args, g.ChannelName, g.HistoryKey, g.ChannelName+":"+g.HistoryKey)
	}

	tenantFilter := ""
	if !store.IsCrossTenant(ctx) {
		tid := store.TenantIDFromContext(ctx)
		if tid == uuid.Nil {
			tid = store.MasterTenantID
		}
		args = append(args, tid)
		tenantFilter = " AND s.tenant_id = ?"
	}

	rows, err := s.db.QueryContext(ctx,
		`WITH target_groups(channel_name, history_key, map_key) AS (
			VALUES `+strings.Join(valueRows, ",")+`
		)
		SELECT tg.map_key, json_extract(s.metadata, '$.chat_title')
		FROM target_groups tg
		JOIN sessions s
		  ON s.session_key LIKE 'agent:%:' || tg.channel_name || ':group:' || tg.history_key || '%'
		WHERE json_extract(s.metadata, '$.chat_title') != ''`+tenantFilter+`
		ORDER BY s.updated_at DESC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var mapKey, title string
		if err := rows.Scan(&mapKey, &title); err != nil {
			return nil, err
		}
		if _, exists := result[mapKey]; !exists {
			result[mapKey] = title
		}
	}
	return result, rows.Err()
}
