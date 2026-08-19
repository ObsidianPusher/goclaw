package sqlitestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// SQLiteUserStore implements store.UserStore backed by SQLite.
type SQLiteUserStore struct {
	db *sql.DB
}

func NewSQLiteUserStore(db *sql.DB) *SQLiteUserStore {
	return &SQLiteUserStore{db: db}
}

const userSelectCols = `id, user_id, display_name, email, status, metadata, deleted_at, created_at, updated_at`

func (s *SQLiteUserStore) CreateUser(ctx context.Context, user *store.UserData) error {
	if user.ID == uuid.Nil {
		user.ID = store.GenNewID()
	}
	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now
	if len(user.Metadata) == 0 {
		user.Metadata = json.RawMessage(`{}`)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, user_id, display_name, email, status, metadata, deleted_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.UserID, user.DisplayName, user.Email, user.Status, user.Metadata, user.DeletedAt, user.CreatedAt, user.UpdatedAt,
	)
	return err
}

func (s *SQLiteUserStore) GetUser(ctx context.Context, id uuid.UUID) (*store.UserData, error) {
	var row userRow
	err := sqlxDBFor(s.db).GetContext(ctx, &row, `SELECT `+userSelectCols+` FROM users WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	u := row.toUserData()
	return &u, nil
}

func (s *SQLiteUserStore) GetUserByUserID(ctx context.Context, userID string) (*store.UserData, error) {
	var row userRow
	err := sqlxDBFor(s.db).GetContext(ctx, &row, `SELECT `+userSelectCols+` FROM users WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	u := row.toUserData()
	return &u, nil
}

func (s *SQLiteUserStore) ListUsers(ctx context.Context, search string, limit, offset int) ([]store.UserData, error) {
	q := `SELECT ` + userSelectCols + ` FROM users WHERE deleted_at IS NULL`
	args := make([]any, 0, 3)
	if search != "" {
		like := "%" + escapeLike(strings.ToLower(search)) + "%"
		q += ` AND (LOWER(user_id) LIKE ? ESCAPE '\\' OR LOWER(COALESCE(display_name, '')) LIKE ? ESCAPE '\\' OR LOWER(COALESCE(email, '')) LIKE ? ESCAPE '\\')`
		args = append(args, like, like, like)
	}
	q += ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	var rows []userRow
	if err := sqlxDBFor(s.db).SelectContext(ctx, &rows, q, args...); err != nil {
		return nil, err
	}
	out := make([]store.UserData, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toUserData())
	}
	return out, nil
}

func (s *SQLiteUserStore) UpdateUser(ctx context.Context, id uuid.UUID, updates map[string]any) error {
	return execMapUpdate(ctx, s.db, "users", id, updates)
}

func (s *SQLiteUserStore) DeleteUser(ctx context.Context, id uuid.UUID, hard bool) error {
	if hard {
		_, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
		return err
	}
	now := time.Now()
	_, err := s.db.ExecContext(ctx, `UPDATE users SET deleted_at = ?, status = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, now, "disabled", now, id)
	return err
}
