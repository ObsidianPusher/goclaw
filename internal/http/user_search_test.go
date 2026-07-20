package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type searchUserStore struct {
	users []store.UserData
}

func (s searchUserStore) CreateUser(context.Context, *store.UserData) error { return nil }
func (s searchUserStore) GetUser(context.Context, uuid.UUID) (*store.UserData, error) {
	return nil, nil
}
func (s searchUserStore) GetUserByUserID(context.Context, string) (*store.UserData, error) {
	return nil, nil
}
func (s searchUserStore) ListUsers(context.Context, string, int, int) ([]store.UserData, error) {
	return s.users, nil
}
func (s searchUserStore) UpdateUser(context.Context, uuid.UUID, map[string]any) error { return nil }
func (s searchUserStore) DeleteUser(context.Context, uuid.UUID, bool) error            { return nil }

type searchTenantStore struct{}

func (searchTenantStore) CreateTenant(context.Context, *store.TenantData) error { return nil }
func (searchTenantStore) GetTenant(context.Context, uuid.UUID) (*store.TenantData, error) {
	return nil, nil
}
func (searchTenantStore) GetTenantBySlug(context.Context, string) (*store.TenantData, error) { return nil, nil }
func (searchTenantStore) ListTenants(context.Context) ([]store.TenantData, error)            { return nil, nil }
func (searchTenantStore) UpdateTenant(context.Context, uuid.UUID, map[string]any) error       { return nil }
func (searchTenantStore) DeleteTenant(context.Context, uuid.UUID, bool) error                 { return nil }
func (searchTenantStore) AddUser(context.Context, uuid.UUID, string, string) error            { return nil }
func (searchTenantStore) RemoveUser(context.Context, uuid.UUID, string) error                 { return nil }
func (searchTenantStore) GetUserRole(context.Context, uuid.UUID, string) (string, error)      { return "", nil }
func (searchTenantStore) ListUsers(context.Context, uuid.UUID) ([]store.TenantUserData, error) {
	return nil, nil
}
func (searchTenantStore) ListUserTenants(context.Context, string) ([]store.TenantUserData, error) {
	return nil, nil
}
func (searchTenantStore) GetTenantsByIDs(context.Context, []uuid.UUID) ([]store.TenantData, error) {
	return nil, nil
}
func (searchTenantStore) ResolveUserTenant(context.Context, string) (uuid.UUID, error) { return store.MasterTenantID, nil }
func (searchTenantStore) GetTenantUser(context.Context, uuid.UUID) (*store.TenantUserData, error) {
	return nil, nil
}
func (searchTenantStore) CreateTenantUserReturning(context.Context, uuid.UUID, string, string, string) (*store.TenantUserData, error) {
	return nil, nil
}

func TestSearchUsersIncludesGlobalUsers(t *testing.T) {
	h := &ChannelInstancesHandler{
		userStore: searchUserStore{
			users: []store.UserData{
				{UserID: "alice", DisplayName: ptr("Alice"), Email: ptr("alice@example.com")},
			},
		},
		tenantStore: searchTenantStore{},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/users/search?source=user&q=ali", nil)
	req = req.WithContext(store.WithTenantID(context.Background(), store.MasterTenantID))
	rec := httptest.NewRecorder()

	h.handleSearchUsers(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `"source":"user"`) {
		t.Fatalf("response missing user source: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"id":"alice"`) {
		t.Fatalf("response missing alice: %s", rec.Body.String())
	}
}

func ptr[T any](v T) *T { return &v }
