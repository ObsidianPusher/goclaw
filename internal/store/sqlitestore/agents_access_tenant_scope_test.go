package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestSQLiteAgentStore_ListAccessible_ReturnsAllTenantAgents(t *testing.T) {
	db := newAgentAccessTestDB(t)
	tenantID := seedAgentAccessTenant(t, db, "tenant-a", "a")
	_ = seedAgentAccessTenant(t, db, "tenant-b", "b")

	agentStore := NewSQLiteAgentStore(db)
	ctx := store.WithTenantID(context.Background(), tenantID)

	agents, err := agentStore.ListAccessible(ctx, "user-1")
	if err != nil {
		t.Fatalf("ListAccessible() error: %v", err)
	}

	if len(agents) != 2 {
		t.Fatalf("ListAccessible() returned %d agents, want 2", len(agents))
	}

	keys := []string{agents[0].AgentKey, agents[1].AgentKey}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"a-owner-1", "a-owner-2"}) {
		t.Fatalf("ListAccessible() keys = %v, want tenant-local agents only", keys)
	}
}

func TestSQLiteAgentStore_CanAccess_AllowsAnyTenantUser(t *testing.T) {
	db := newAgentAccessTestDB(t)
	tenantID := seedAgentAccessTenant(t, db, "tenant-a", "a")
	otherTenantID := seedAgentAccessTenant(t, db, "tenant-b", "b")

	agentStore := NewSQLiteAgentStore(db)
	ctx := store.WithTenantID(context.Background(), tenantID)

	tenantAgent, err := agentStore.GetByKey(ctx, "a-owner-2")
	if err != nil {
		t.Fatalf("GetByKey() tenant agent error: %v", err)
	}

	ok, role, err := agentStore.CanAccess(ctx, tenantAgent.ID, "user-1")
	if err != nil {
		t.Fatalf("CanAccess() tenant agent error: %v", err)
	}
	if !ok || role != "user" {
		t.Fatalf("CanAccess() tenant agent = (%v, %q), want (true, %q)", ok, role, "user")
	}

	otherCtx := store.WithTenantID(context.Background(), otherTenantID)
	otherAgent, err := agentStore.GetByKey(otherCtx, "b-owner-1")
	if err != nil {
		t.Fatalf("GetByKey() other tenant agent error: %v", err)
	}

	ok, _, err = agentStore.CanAccess(ctx, otherAgent.ID, "user-1")
	if err == nil || ok {
		t.Fatalf("CanAccess() cross-tenant = (%v, %v), want denied with error", ok, err)
	}
}

func newAgentAccessTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := OpenDB(filepath.Join(t.TempDir(), "agent_access_test.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	if err := EnsureSchema(db); err != nil {
		db.Close()
		t.Fatalf("EnsureSchema: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedAgentAccessTenant(t *testing.T, db *sql.DB, namePrefix, keyPrefix string) uuid.UUID {
	t.Helper()

	tenantID := uuid.Must(uuid.NewV7())
	slug := keyPrefix + tenantID.String()[:8]
	tenantStore := NewSQLiteTenantStore(db)
	agentStore := NewSQLiteAgentStore(db)
	if err := tenantStore.CreateTenant(context.Background(), &store.TenantData{
		ID:     tenantID,
		Name:   namePrefix,
		Slug:   slug,
		Status: store.TenantStatusActive,
	}); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	for i := 1; i <= 2; i++ {
		agentKey := fmt.Sprintf("%s-owner-%d", keyPrefix, i)
		ownerID := fmt.Sprintf("owner-%d", i)
		if err := agentStore.Create(context.Background(), &store.AgentData{
			BaseModel:           store.BaseModel{ID: uuid.Must(uuid.NewV7())},
			TenantID:            tenantID,
			AgentKey:            agentKey,
			DisplayName:         agentKey,
			OwnerID:             ownerID,
			Provider:            "test",
			Model:               "test-model",
			Workspace:           ".",
			RestrictToWorkspace: true,
			AgentType:           store.AgentTypePredefined,
			Status:              store.AgentStatusActive,
		}); err != nil {
			t.Fatalf("seed agent %d: %v", i, err)
		}
	}

	return tenantID
}
