package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

var errChannelInstanceNotFound = errors.New("channel instance not found")

type deleteChannelInstanceStore struct {
	instance  *store.ChannelInstanceData
	deletedID uuid.UUID
}

func (s *deleteChannelInstanceStore) Create(context.Context, *store.ChannelInstanceData) error {
	return nil
}

func (s *deleteChannelInstanceStore) Get(_ context.Context, id uuid.UUID) (*store.ChannelInstanceData, error) {
	if s.instance != nil && s.instance.ID == id {
		return s.instance, nil
	}
	return nil, errChannelInstanceNotFound
}

func (s *deleteChannelInstanceStore) GetByName(context.Context, string) (*store.ChannelInstanceData, error) {
	return nil, errChannelInstanceNotFound
}

func (s *deleteChannelInstanceStore) Update(context.Context, uuid.UUID, map[string]any) error {
	return nil
}

func (s *deleteChannelInstanceStore) Delete(_ context.Context, id uuid.UUID) error {
	s.deletedID = id
	return nil
}

func (s *deleteChannelInstanceStore) ListEnabled(context.Context) ([]store.ChannelInstanceData, error) {
	return nil, nil
}

func (s *deleteChannelInstanceStore) ListAll(context.Context) ([]store.ChannelInstanceData, error) {
	return nil, nil
}

func (s *deleteChannelInstanceStore) ListAllInstances(context.Context) ([]store.ChannelInstanceData, error) {
	return nil, nil
}

func (s *deleteChannelInstanceStore) ListAllEnabled(context.Context) ([]store.ChannelInstanceData, error) {
	return nil, nil
}

func (s *deleteChannelInstanceStore) ListPaged(context.Context, store.ChannelInstanceListOpts) ([]store.ChannelInstanceData, error) {
	return nil, nil
}

func (s *deleteChannelInstanceStore) CountInstances(context.Context, store.ChannelInstanceListOpts) (int, error) {
	return 0, nil
}

func TestChannelInstancesHandleDeleteDeletesNonDefaultInstance(t *testing.T) {
	instID := uuid.New()
	st := &deleteChannelInstanceStore{
		instance: &store.ChannelInstanceData{
			BaseModel: store.BaseModel{ID: instID},
			Name:      "telegram-bot-1",
		},
	}
	h := &ChannelInstancesHandler{store: st}

	req := httptest.NewRequest(http.MethodDelete, "/v1/channels/instances/"+instID.String(), nil)
	req.SetPathValue("id", instID.String())
	req = req.WithContext(store.WithTenantID(context.Background(), store.MasterTenantID))
	rec := httptest.NewRecorder()

	h.handleDelete(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if st.deletedID != instID {
		t.Fatalf("deleted id = %s, want %s", st.deletedID, instID)
	}
}

func TestChannelInstancesHandleDeleteDeletesDefaultInstance(t *testing.T) {
	instID := uuid.New()
	st := &deleteChannelInstanceStore{
		instance: &store.ChannelInstanceData{
			BaseModel: store.BaseModel{ID: instID},
			Name:      "telegram/default",
		},
	}
	h := &ChannelInstancesHandler{store: st}

	req := httptest.NewRequest(http.MethodDelete, "/v1/channels/instances/"+instID.String(), nil)
	req.SetPathValue("id", instID.String())
	req = req.WithContext(store.WithTenantID(context.Background(), store.MasterTenantID))
	rec := httptest.NewRecorder()

	h.handleDelete(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if st.deletedID != instID {
		t.Fatalf("deleted id = %s, want %s", st.deletedID, instID)
	}
}
