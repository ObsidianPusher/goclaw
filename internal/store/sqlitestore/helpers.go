package sqlitestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/store/base"
)

// --- Nullable helpers (delegated to base/) ---

var (
	nilStr     = base.NilStr
	nilInt     = base.NilInt
	nilUUID    = base.NilUUID
	nilTime    = base.NilTime
	derefStr   = base.DerefStr
	derefUUID  = base.DerefUUID
	derefBytes = base.DerefBytes
)

// --- JSON helpers (delegated to base/) ---

var (
	jsonOrEmpty      = base.JsonOrEmpty
	jsonOrEmptyArray = base.JsonOrEmptyArray
	jsonOrNull       = base.JsonOrNull
)

// --- Column/table validation (delegated to base/) ---

var validColumnName = base.ValidColumnName
var tableHasUpdatedAt = base.TableHasUpdatedAt

// --- SQLite-specific helpers ---

// escapeLike escapes wildcard characters for SQL LIKE clauses.
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// jsonStringArray converts a Go string slice to a JSON array string for SQLite storage.
// SQLite stores arrays as JSON text (no native array type).
func jsonStringArray(arr []string) string {
	if arr == nil {
		return "[]"
	}
	data, _ := json.Marshal(arr)
	return string(data)
}

// scanJSONStringArray parses a JSON array stored as TEXT into a Go string slice.
func scanJSONStringArray(data []byte, dest *[]string) {
	if data == nil || len(data) == 0 {
		return
	}
	_ = json.Unmarshal(data, dest)
}

// sqliteVal marshals complex Go types (maps, slices) to JSON strings
// since the SQLite driver cannot serialize them directly.
func sqliteVal(v any) any {
	if v == nil {
		return nil
	}
	switch typed := v.(type) {
	case string, int, int64, float64, bool, time.Time, []byte, json.RawMessage:
		return v
	case *time.Time:
		if typed == nil {
			return nil
		}
		return *typed
	}
	// For maps, slices, etc. — marshal to JSON string.
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return string(b)
}

// --- Dynamic UPDATE helpers (using base.BuildMapUpdate) ---

// execMapUpdate builds and runs a dynamic UPDATE with ? placeholders.
func execMapUpdate(ctx context.Context, db *sql.DB, table string, id uuid.UUID, updates map[string]any) error {
	query, args, err := base.BuildMapUpdate(sqliteDialect, table, id, updates)
	if err != nil {
		slog.Warn("security.invalid_column_name", "table", table, "error", err)
		return err
	}
	if query == "" {
		return nil
	}
	_, err = db.ExecContext(ctx, query, args...)
	return err
}

// execMapUpdateWhereTenant builds and runs a dynamic UPDATE with ? placeholders,
// adding both id and tenant_id to the WHERE clause for tenant-scoped updates.
func execMapUpdateWhereTenant(ctx context.Context, db *sql.DB, table string, updates map[string]any, id, tenantID uuid.UUID) error {
	query, args, err := base.BuildMapUpdateWhereTenant(sqliteDialect, table, updates, id, tenantID)
	if err != nil {
		slog.Warn("security.invalid_column_name", "table", table, "error", err)
		return err
	}
	if query == "" {
		return nil
	}
	_, err = db.ExecContext(ctx, query, args...)
	return err
}

// execMapUpdateWithVersion builds and runs a dynamic UPDATE with optimistic locking (version check).
// Returns ErrVersionConflict if the version doesn't match (concurrent modification detected).
func execMapUpdateWithVersion(ctx context.Context, db *sql.DB, table string, id uuid.UUID, updates map[string]any, currentVersion int) error {
	query, args, err := base.BuildMapUpdate(sqliteDialect, table, id, updates)
	if err != nil {
		slog.Warn("security.invalid_column_name", "table", table, "error", err)
		return err
	}
	if query == "" {
		return nil
	}
	// Append version check to WHERE clause
	query = strings.TrimSuffix(query, ";")
	query += " AND version = ?"
	args = append(args, currentVersion)

	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return store.ErrVersionConflict
	}
	return nil
}

// execMapUpdateWhereTenantAndVersion builds and runs a dynamic UPDATE with tenant scoping and optimistic locking.
// Returns ErrVersionConflict if the version doesn't match (concurrent modification detected).
func execMapUpdateWhereTenantAndVersion(ctx context.Context, db *sql.DB, table string, updates map[string]any, id, tenantID uuid.UUID, currentVersion int) error {
	query, args, err := base.BuildMapUpdateWhereTenant(sqliteDialect, table, updates, id, tenantID)
	if err != nil {
		slog.Warn("security.invalid_column_name", "table", table, "error", err)
		return err
	}
	if query == "" {
		return nil
	}
	// Append version check to WHERE clause
	query = strings.TrimSuffix(query, ";")
	query += " AND version = ?"
	args = append(args, currentVersion)

	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return store.ErrVersionConflict
	}
	return nil
}

// --- Tenant filter helpers ---

func tenantIDForInsert(ctx context.Context) uuid.UUID {
	return base.TenantIDForInsert(store.TenantIDFromContext(ctx), store.MasterTenantID)
}

func requireTenantID(ctx context.Context) (uuid.UUID, error) {
	tid := store.TenantIDFromContext(ctx)
	if err := base.RequireTenantID(tid); err != nil {
		return uuid.Nil, err
	}
	return tid, nil
}
