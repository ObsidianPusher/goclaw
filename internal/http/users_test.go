package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type recordingUserStore struct {
	created *store.UserData
}

func (s *recordingUserStore) CreateUser(_ context.Context, user *store.UserData) error {
	dup := *user
	s.created = &dup
	return nil
}
func (s *recordingUserStore) GetUser(context.Context, uuid.UUID) (*store.UserData, error) { return nil, errors.New("not found") }
func (s *recordingUserStore) GetUserByUserID(context.Context, string) (*store.UserData, error) {
	return nil, errors.New("not found")
}
func (s *recordingUserStore) ListUsers(context.Context, string, int, int) ([]store.UserData, error) {
	return nil, nil
}
func (s *recordingUserStore) UpdateUser(context.Context, uuid.UUID, map[string]any) error { return nil }
func (s *recordingUserStore) DeleteUser(context.Context, uuid.UUID, bool) error           { return nil }

type recordingTenantStore struct {
	addedTenantID uuid.UUID
	addedUserID   string
	addedRole     string
}

func (s *recordingTenantStore) CreateTenant(context.Context, *store.TenantData) error { return nil }
func (s *recordingTenantStore) GetTenant(context.Context, uuid.UUID) (*store.TenantData, error) {
	return nil, errors.New("not found")
}
func (s *recordingTenantStore) GetTenantBySlug(context.Context, string) (*store.TenantData, error) {
	return nil, errors.New("not found")
}
func (s *recordingTenantStore) ListTenants(context.Context) ([]store.TenantData, error) { return nil, nil }
func (s *recordingTenantStore) UpdateTenant(context.Context, uuid.UUID, map[string]any) error {
	return nil
}
func (s *recordingTenantStore) DeleteTenant(context.Context, uuid.UUID, bool) error { return nil }
func (s *recordingTenantStore) AddUser(_ context.Context, tenantID uuid.UUID, userID, role string) error {
	s.addedTenantID = tenantID
	s.addedUserID = userID
	s.addedRole = role
	return nil
}
func (s *recordingTenantStore) RemoveUser(context.Context, uuid.UUID, string) error { return nil }
func (s *recordingTenantStore) GetUserRole(context.Context, uuid.UUID, string) (string, error) {
	return "", nil
}
func (s *recordingTenantStore) ListUsers(context.Context, uuid.UUID) ([]store.TenantUserData, error) {
	return nil, nil
}
func (s *recordingTenantStore) ListUserTenants(context.Context, string) ([]store.TenantUserData, error) {
	return nil, nil
}
func (s *recordingTenantStore) GetTenantsByIDs(context.Context, []uuid.UUID) ([]store.TenantData, error) {
	return nil, nil
}
func (s *recordingTenantStore) ResolveUserTenant(context.Context, string) (uuid.UUID, error) {
	return store.MasterTenantID, nil
}
func (s *recordingTenantStore) GetTenantUser(context.Context, uuid.UUID) (*store.TenantUserData, error) {
	return nil, nil
}
func (s *recordingTenantStore) CreateTenantUserReturning(context.Context, uuid.UUID, string, string, string) (*store.TenantUserData, error) {
	return nil, nil
}

func TestUsersCreateAutoAddsMasterTenantMembership(t *testing.T) {
	users := &recordingUserStore{}
	tenants := &recordingTenantStore{}
	h := NewUsersHandler(users, tenants)

	body := map[string]any{
		"user_id":      "new-user",
		"display_name": "New User",
	}
	payload, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/users", bytes.NewReader(payload))
	req = req.WithContext(store.WithLocale(req.Context(), "zh"))
	req = req.WithContext(store.WithRole(req.Context(), "admin"))
	rec := httptest.NewRecorder()

	h.handleCreate(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if users.created == nil || users.created.UserID != "new-user" {
		t.Fatalf("user not created correctly: %#v", users.created)
	}
	if tenants.addedTenantID != store.MasterTenantID {
		t.Fatalf("tenant_id = %s, want %s", tenants.addedTenantID, store.MasterTenantID)
	}
	if tenants.addedUserID != "new-user" {
		t.Fatalf("added user_id = %q, want %q", tenants.addedUserID, "new-user")
	}
	if tenants.addedRole != store.TenantRoleMember {
		t.Fatalf("added role = %q, want %q", tenants.addedRole, store.TenantRoleMember)
	}
}
