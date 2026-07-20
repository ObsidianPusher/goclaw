package sqlitestore

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestSQLiteTenantStore_SoftDeletedTenantIsExcludedFromMembershipQueries(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	tenantStore := NewSQLiteTenantStore(db)
	ctx := context.Background()

	activeTenant := &store.TenantData{
		ID:     uuid.New(),
		Name:   "Active",
		Slug:   "active-tenant",
		Status: store.TenantStatusActive,
	}
	deletedTenant := &store.TenantData{
		ID:     uuid.New(),
		Name:   "Deleted",
		Slug:   "deleted-tenant",
		Status: store.TenantStatusActive,
	}
	if err := tenantStore.CreateTenant(ctx, activeTenant); err != nil {
		t.Fatalf("CreateTenant(active): %v", err)
	}
	if err := tenantStore.CreateTenant(ctx, deletedTenant); err != nil {
		t.Fatalf("CreateTenant(deleted): %v", err)
	}
	if err := tenantStore.AddUser(ctx, activeTenant.ID, "alice", store.TenantRoleAdmin); err != nil {
		t.Fatalf("AddUser(active): %v", err)
	}
	if err := tenantStore.AddUser(ctx, deletedTenant.ID, "alice", store.TenantRoleViewer); err != nil {
		t.Fatalf("AddUser(deleted): %v", err)
	}
	if err := tenantStore.DeleteTenant(ctx, deletedTenant.ID, false); err != nil {
		t.Fatalf("DeleteTenant(soft): %v", err)
	}

	userTenants, err := tenantStore.ListUserTenants(ctx, "alice")
	if err != nil {
		t.Fatalf("ListUserTenants: %v", err)
	}
	if len(userTenants) != 1 || userTenants[0].TenantID != activeTenant.ID {
		t.Fatalf("ListUserTenants = %+v, want only active tenant %s", userTenants, activeTenant.ID)
	}

	resolvedTenantID, err := tenantStore.ResolveUserTenant(ctx, "alice")
	if err != nil {
		t.Fatalf("ResolveUserTenant: %v", err)
	}
	if resolvedTenantID != activeTenant.ID {
		t.Fatalf("ResolveUserTenant = %s, want %s", resolvedTenantID, activeTenant.ID)
	}

	deletedTenantUsers, err := tenantStore.ListUsers(ctx, deletedTenant.ID)
	if err != nil {
		t.Fatalf("ListUsers(deleted): %v", err)
	}
	if len(deletedTenantUsers) != 0 {
		t.Fatalf("ListUsers(deleted) = %+v, want empty", deletedTenantUsers)
	}
}

func TestSQLiteTenantStore_ResolveUserTenantFallsBackWhenOnlyDeletedTenantsRemain(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	tenantStore := NewSQLiteTenantStore(db)
	ctx := context.Background()

	tenant := &store.TenantData{
		ID:     uuid.New(),
		Name:   "Soon Deleted",
		Slug:   "soon-deleted",
		Status: store.TenantStatusActive,
	}
	if err := tenantStore.CreateTenant(ctx, tenant); err != nil {
		t.Fatalf("CreateTenant: %v", err)
	}
	if err := tenantStore.AddUser(ctx, tenant.ID, "bob", store.TenantRoleMember); err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	if err := tenantStore.DeleteTenant(ctx, tenant.ID, false); err != nil {
		t.Fatalf("DeleteTenant(soft): %v", err)
	}

	resolvedTenantID, err := tenantStore.ResolveUserTenant(ctx, "bob")
	if err != nil {
		t.Fatalf("ResolveUserTenant: %v", err)
	}
	if resolvedTenantID != store.MasterTenantID {
		t.Fatalf("ResolveUserTenant = %s, want master tenant %s", resolvedTenantID, store.MasterTenantID)
	}
}

func TestSQLiteTenantStore_SQLXQueriesStayBoundToStoreDatabase(t *testing.T) {
	db1 := openTestDB(t)
	db2 := openTestDB(t)
	for _, db := range []*sql.DB{db1, db2} {
		if err := EnsureSchema(db); err != nil {
			t.Fatalf("EnsureSchema: %v", err)
		}
	}

	initSqlx(db1)
	initSqlx(db2)

	store1 := NewSQLiteTenantStore(db1)
	store2 := NewSQLiteTenantStore(db2)
	ctx := context.Background()

	tenant := &store.TenantData{
		ID:     uuid.New(),
		Name:   "Only In DB2",
		Slug:   "only-in-db2",
		Status: store.TenantStatusActive,
	}
	if err := store2.CreateTenant(ctx, tenant); err != nil {
		t.Fatalf("CreateTenant(db2): %v", err)
	}

	tenants1, err := store1.ListTenants(ctx)
	if err != nil {
		t.Fatalf("ListTenants(db1): %v", err)
	}
	if len(tenants1) != 1 || tenants1[0].ID != store.MasterTenantID {
		t.Fatalf("ListTenants(db1) = %+v, want only master tenant", tenants1)
	}

	tenants2, err := store2.ListTenants(ctx)
	if err != nil {
		t.Fatalf("ListTenants(db2): %v", err)
	}
	if len(tenants2) != 2 {
		t.Fatalf("ListTenants(db2) count = %d, want 2", len(tenants2))
	}
}
