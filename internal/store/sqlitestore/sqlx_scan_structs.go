package sqlitestore

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// sqliteJSONRawMessage accepts either TEXT or BLOB JSON values from SQLite.
// modernc/sqlite may surface TEXT columns as string, while sqlx/sql.Scanner
// for json.RawMessage only accepts []byte. This shim keeps scans portable.
type sqliteJSONRawMessage json.RawMessage

func (m *sqliteJSONRawMessage) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*m = nil
		return nil
	case []byte:
		*m = append((*m)[:0], v...)
		return nil
	case string:
		*m = append((*m)[:0], v...)
		return nil
	default:
		return fmt.Errorf("sqliteJSONRawMessage: unsupported scan type %T", src)
	}
}

func (m sqliteJSONRawMessage) Value() (driver.Value, error) {
	if len(m) == 0 {
		return nil, nil
	}
	return []byte(m), nil
}

// providerRow is a scan struct for llm_providers rows.
// Uses sqliteTime for created_at/updated_at to handle SQLite text timestamps.
type providerRow struct {
	ID           uuid.UUID            `json:"id" db:"id"`
	Name         string               `json:"name" db:"name"`
	DisplayName  string               `json:"display_name" db:"display_name"`
	ProviderType string               `json:"provider_type" db:"provider_type"`
	APIBase      string               `json:"api_base" db:"api_base"`
	APIKey       string               `json:"api_key" db:"api_key"`
	Enabled      bool                 `json:"enabled" db:"enabled"`
	Settings     sqliteJSONRawMessage `json:"settings" db:"settings"`
	CreatedAt    sqliteTime           `json:"created_at" db:"created_at"`
	UpdatedAt    sqliteTime           `json:"updated_at" db:"updated_at"`
	TenantID     uuid.UUID            `json:"tenant_id" db:"tenant_id"`
}

func (r *providerRow) toLLMProviderData() store.LLMProviderData {
	return store.LLMProviderData{
		BaseModel:    store.BaseModel{ID: r.ID, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time},
		TenantID:     r.TenantID,
		Name:         r.Name,
		DisplayName:  r.DisplayName,
		ProviderType: r.ProviderType,
		APIBase:      r.APIBase,
		APIKey:       r.APIKey,
		Enabled:      r.Enabled,
		Settings:     json.RawMessage(r.Settings),
	}
}

// tenantRow is a scan struct for tenants rows.
type tenantRow struct {
	ID        uuid.UUID            `json:"id" db:"id"`
	Name      string               `json:"name" db:"name"`
	Slug      string               `json:"slug" db:"slug"`
	Status    string               `json:"status" db:"status"`
	Settings  sqliteJSONRawMessage `json:"settings" db:"settings"`
	DeletedAt *sqliteTime          `json:"deleted_at" db:"deleted_at"`
	CreatedAt sqliteTime           `json:"created_at" db:"created_at"`
	UpdatedAt sqliteTime           `json:"updated_at" db:"updated_at"`
}

func (r *tenantRow) toTenantData() store.TenantData {
	return store.TenantData{
		ID:        r.ID,
		Name:      r.Name,
		Slug:      r.Slug,
		Status:    r.Status,
		Settings:  json.RawMessage(r.Settings),
		DeletedAt: sqliteTimePtrToTime(r.DeletedAt),
		CreatedAt: r.CreatedAt.Time,
		UpdatedAt: r.UpdatedAt.Time,
	}
}

type userRow struct {
	ID          uuid.UUID            `json:"id" db:"id"`
	UserID      string               `json:"user_id" db:"user_id"`
	DisplayName *string              `json:"display_name" db:"display_name"`
	Email       *string              `json:"email" db:"email"`
	Status      string               `json:"status" db:"status"`
	Metadata    sqliteJSONRawMessage `json:"metadata" db:"metadata"`
	DeletedAt   *sqliteTime          `json:"deleted_at" db:"deleted_at"`
	CreatedAt   sqliteTime           `json:"created_at" db:"created_at"`
	UpdatedAt   sqliteTime           `json:"updated_at" db:"updated_at"`
}

func (r *userRow) toUserData() store.UserData {
	return store.UserData{
		ID:          r.ID,
		UserID:      r.UserID,
		DisplayName: r.DisplayName,
		Email:       r.Email,
		Status:      r.Status,
		Metadata:    json.RawMessage(r.Metadata),
		DeletedAt:   sqliteTimePtrToTime(r.DeletedAt),
		CreatedAt:   r.CreatedAt.Time,
		UpdatedAt:   r.UpdatedAt.Time,
	}
}

// tenantUserRow is a scan struct for tenant_users rows.
type tenantUserRow struct {
	ID          uuid.UUID            `json:"id" db:"id"`
	TenantID    uuid.UUID            `json:"tenant_id" db:"tenant_id"`
	UserID      string               `json:"user_id" db:"user_id"`
	DisplayName *string              `json:"display_name" db:"display_name"`
	Role        string               `json:"role" db:"role"`
	Metadata    sqliteJSONRawMessage `json:"metadata" db:"metadata"`
	CreatedAt   sqliteTime           `json:"created_at" db:"created_at"`
	UpdatedAt   sqliteTime           `json:"updated_at" db:"updated_at"`
}

func (r *tenantUserRow) toTenantUserData() store.TenantUserData {
	return store.TenantUserData{
		ID:          r.ID,
		TenantID:    r.TenantID,
		UserID:      r.UserID,
		DisplayName: r.DisplayName,
		Role:        r.Role,
		Metadata:    json.RawMessage(r.Metadata),
		CreatedAt:   r.CreatedAt.Time,
		UpdatedAt:   r.UpdatedAt.Time,
	}
}

func sqliteTimePtrToTime(v *sqliteTime) *time.Time {
	if v == nil {
		return nil
	}
	t := v.Time
	return &t
}

// mcpServerRow is a scan struct for mcp_servers rows.
// Pointer fields handle nullable columns that sqlx maps to empty string otherwise.
type mcpServerRow struct {
	ID          uuid.UUID            `json:"id" db:"id"`
	Name        string               `json:"name" db:"name"`
	DisplayName *string              `json:"display_name" db:"display_name"`
	Transport   string               `json:"transport" db:"transport"`
	Command     *string              `json:"command" db:"command"`
	Args        sqliteJSONRawMessage `json:"args" db:"args"`
	URL         *string              `json:"url" db:"url"`
	Headers     sqliteJSONRawMessage `json:"headers" db:"headers"`
	Env         sqliteJSONRawMessage `json:"env" db:"env"`
	APIKey      *string              `json:"api_key" db:"api_key"`
	ToolPrefix  *string              `json:"tool_prefix" db:"tool_prefix"`
	TimeoutSec  int                  `json:"timeout_sec" db:"timeout_sec"`
	Settings    sqliteJSONRawMessage `json:"settings" db:"settings"`
	Enabled     bool                 `json:"enabled" db:"enabled"`
	CreatedBy   string               `json:"created_by" db:"created_by"`
	CreatedAt   sqliteTime           `json:"created_at" db:"created_at"`
	UpdatedAt   sqliteTime           `json:"updated_at" db:"updated_at"`
}

func (r *mcpServerRow) toMCPServerData() store.MCPServerData {
	return store.MCPServerData{
		BaseModel:   store.BaseModel{ID: r.ID, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time},
		Name:        r.Name,
		DisplayName: derefStr(r.DisplayName),
		Transport:   r.Transport,
		Command:     derefStr(r.Command),
		Args:        json.RawMessage(r.Args),
		URL:         derefStr(r.URL),
		Headers:     json.RawMessage(r.Headers),
		Env:         json.RawMessage(r.Env),
		APIKey:      derefStr(r.APIKey),
		ToolPrefix:  derefStr(r.ToolPrefix),
		TimeoutSec:  r.TimeoutSec,
		Settings:    json.RawMessage(r.Settings),
		Enabled:     r.Enabled,
		CreatedBy:   r.CreatedBy,
	}
}
