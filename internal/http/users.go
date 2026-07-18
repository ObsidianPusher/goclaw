package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

type UsersHandler struct {
	users   store.UserStore
	tenants store.TenantStore
}

func NewUsersHandler(users store.UserStore, tenants store.TenantStore) *UsersHandler {
	return &UsersHandler{users: users, tenants: tenants}
}

func (h *UsersHandler) RegisterRoutes(mux *http.ServeMux) {
	admin := func(next http.HandlerFunc) http.HandlerFunc {
		return requireAuth(permissions.RoleAdmin, next)
	}
	mux.HandleFunc("GET /v1/users", admin(h.handleList))
	mux.HandleFunc("GET /v1/users/{id}", admin(h.handleGet))
	mux.HandleFunc("POST /v1/users", admin(h.handleCreate))
	mux.HandleFunc("PATCH /v1/users/{id}", admin(h.handleUpdate))
	mux.HandleFunc("DELETE /v1/users/{id}", admin(h.handleDelete))
}

func (h *UsersHandler) handleList(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	search := r.URL.Query().Get("q")
	limit := 50
	offset := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	users, err := h.users.ListUsers(r.Context(), search, limit, offset)
	if err != nil {
		slog.Error("users.list failed", "error", err)
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, i18n.T(locale, i18n.MsgFailedToList, "users"))
		return
	}
	if users == nil {
		users = []store.UserData{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *UsersHandler) handleGet(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgInvalidID, "user"))
		return
	}
	user, err := h.users.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "user", id.String()))
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *UsersHandler) handleCreate(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	var input struct {
		UserID      string          `json:"user_id"`
		DisplayName *string         `json:"display_name"`
		Email       *string         `json:"email"`
		Status      string          `json:"status"`
		Metadata    json.RawMessage `json:"metadata"`
	}
	if !bindJSON(w, r, locale, &input) {
		return
	}
	if input.UserID == "" {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgRequired, "user_id"))
		return
	}
	user := &store.UserData{
		ID:          store.GenNewID(),
		UserID:      input.UserID,
		DisplayName: input.DisplayName,
		Email:       input.Email,
		Status:      input.Status,
		Metadata:    input.Metadata,
	}
	if user.Status == "" {
		user.Status = "active"
	}
	if err := h.users.CreateUser(r.Context(), user); err != nil {
		slog.Error("users.create failed", "error", err)
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, i18n.T(locale, i18n.MsgFailedToCreate, "user", err.Error()))
		return
	}
	if h.tenants != nil {
		if err := h.tenants.AddUser(r.Context(), store.MasterTenantID, user.UserID, store.TenantRoleMember); err != nil {
			slog.Error("users.create default tenant membership failed", "user_id", user.UserID, "error", err)
			if delErr := h.users.DeleteUser(r.Context(), user.ID, true); delErr != nil {
				slog.Error("users.create rollback failed", "user_id", user.UserID, "error", delErr)
			}
			writeError(w, http.StatusInternalServerError, protocol.ErrInternal, i18n.T(locale, i18n.MsgFailedToCreate, "tenant membership", err.Error()))
			return
		}
	}
	writeJSON(w, http.StatusCreated, user)
}

func (h *UsersHandler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgInvalidID, "user"))
		return
	}
	var input map[string]any
	if !bindJSON(w, r, locale, &input) {
		return
	}
	if len(input) == 0 {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgInvalidUpdates))
		return
	}
	if err := h.users.UpdateUser(r.Context(), id, input); err != nil {
		slog.Error("users.update failed", "error", err)
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, i18n.T(locale, i18n.MsgFailedToUpdate, "user", err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (h *UsersHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgInvalidID, "user"))
		return
	}
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.users.DeleteUser(r.Context(), id, hard); err != nil {
		slog.Error("users.delete failed", "error", err)
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, i18n.T(locale, i18n.MsgFailedToDelete, "user", err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}
