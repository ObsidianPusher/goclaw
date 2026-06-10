package http

import (
	"context"
	"net/http"
	"strconv"

	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/sessionops"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

type SessionThreadsHandler struct {
	sessions store.SessionStore
}

func NewSessionThreadsHandler(sessions store.SessionStore) *SessionThreadsHandler {
	return &SessionThreadsHandler{sessions: sessions}
}

func (h *SessionThreadsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("DELETE /v1/sessions/{key}/threads/{index}", requireAuth(permissions.RoleOperator, h.handleDeleteThread))
}

func (h *SessionThreadsHandler) handleDeleteThread(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	ctx := r.Context()

	key := r.PathValue("key")
	indexRaw := r.PathValue("index")
	if key == "" || indexRaw == "" {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgRequired, "key/index"))
		return
	}
	index, err := strconv.Atoi(indexRaw)
	if err != nil || index < 0 {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, i18n.T(locale, i18n.MsgInvalidRequest))
		return
	}

	if !h.canDeleteSession(ctx, key) {
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized, i18n.T(locale, i18n.MsgPermissionDenied, "session"))
		return
	}
	if !sessionops.DeleteSessionThread(ctx, h.sessions, key, index) {
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "message thread", ""))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *SessionThreadsHandler) canDeleteSession(ctx context.Context, key string) bool {
	role := permissions.Role(store.RoleFromContext(ctx))
	if role == permissions.RoleOwner || role == permissions.RoleAdmin {
		return true
	}
	userID := store.UserIDFromContext(ctx)
	if userID == "" {
		return false
	}
	sess := h.sessions.Get(ctx, key)
	if sess == nil {
		return false
	}
	return sess.UserID == userID
}
