package http

import (
	"net/http"
	"strconv"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/sessionops"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

type SessionsHandler struct {
	sessions   store.SessionStore
	agentStore store.AgentStore
	msgBus     *bus.MessageBus
	cfg        *config.Config
}

func NewSessionsHandler(sessions store.SessionStore, agentStore store.AgentStore, msgBus *bus.MessageBus, cfg *config.Config) *SessionsHandler {
	return &SessionsHandler{sessions: sessions, agentStore: agentStore, msgBus: msgBus, cfg: cfg}
}

func (h *SessionsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/sessions", requireAuth("", h.handleList))
	mux.HandleFunc("GET /v1/sessions/{key}", requireAuth("", h.handlePreview))
	mux.HandleFunc("PATCH /v1/sessions/{key}", requireAuth(permissions.RoleOperator, h.handlePatch))
	mux.HandleFunc("DELETE /v1/sessions/{key}", requireAuth(permissions.RoleOperator, h.handleDelete))
	mux.HandleFunc("POST /v1/sessions/{key}/reset", requireAuth(permissions.RoleOperator, h.handleReset))
}

func (h *SessionsHandler) handleList(w http.ResponseWriter, r *http.Request) {
	limit := 20
	offset := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}

	role := permissions.Role(store.RoleFromContext(r.Context()))
	userID := store.UserIDFromContext(r.Context())
	opts := store.SessionListOpts{
		AgentID:  r.URL.Query().Get("agentId"),
		Channel:  r.URL.Query().Get("channel"),
		Limit:    limit,
		Offset:   offset,
		TenantID: store.TenantIDFromContext(r.Context()),
	}
	if !sessionops.CanSeeAll(role, h.cfg.Gateway.OwnerIDs, userID) {
		opts.UserID = userID
	}

	result := h.sessions.ListPagedRich(r.Context(), opts)
	writeJSON(w, http.StatusOK, map[string]any{
		"sessions": result.Sessions,
		"total":    result.Total,
		"limit":    limit,
		"offset":   offset,
	})
}

func (h *SessionsHandler) handlePreview(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	key := r.PathValue("key")
	allowed, exists := sessionops.CanAccessSession(
		r.Context(),
		h.sessions,
		permissions.Role(store.RoleFromContext(r.Context())),
		h.cfg.Gateway.OwnerIDs,
		store.UserIDFromContext(r.Context()),
		key,
	)
	if !exists {
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "session", key))
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized, i18n.T(locale, i18n.MsgPermissionDenied, "session"))
		return
	}

	workspace := resolveSessionWorkspace(r.Context(), h.sessions, h.agentStore, h.cfg, key, "", store.UserIDFromContext(r.Context()))
	history := store.TranscriptMessages(r.Context(), h.sessions, key)
	summary := h.sessions.GetSummary(r.Context(), key)
	secret := FileSigningKey()
	for i := range history {
		history[i].Content = SignFileURLsWithWorkspace(history[i].Content, workspace, secret)
		for j := range history[i].MediaRefs {
			history[i].MediaRefs[j].Path = SignMediaPathWithWorkspace(history[i].MediaRefs[j].Path, workspace, secret)
		}
	}
	summary = SignFileURLsWithWorkspace(summary, workspace, secret)
	var usage any
	if sess := h.sessions.Get(r.Context(), key); sess != nil {
		stats := store.BuildSessionUsageStats(sess)
		if stats.ContextWindow <= 0 {
			stats.ContextWindow = h.sessions.GetContextWindow(r.Context(), key)
		}
		usage = stats
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"key":      key,
		"messages": history,
		"summary":  summary,
		"usage":    usage,
	})
}

func (h *SessionsHandler) handlePatch(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	key := r.PathValue("key")
	allowed, exists := sessionops.CanAccessSession(
		r.Context(),
		h.sessions,
		permissions.Role(store.RoleFromContext(r.Context())),
		h.cfg.Gateway.OwnerIDs,
		store.UserIDFromContext(r.Context()),
		key,
	)
	if !exists {
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "session", key))
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized, i18n.T(locale, i18n.MsgPermissionDenied, "session"))
		return
	}

	var body struct {
		Label    *string           `json:"label,omitempty"`
		Model    *string           `json:"model,omitempty"`
		Metadata map[string]string `json:"metadata,omitempty"`
	}
	if !bindJSON(w, r, locale, &body) {
		return
	}

	if body.Label != nil {
		h.sessions.SetLabel(r.Context(), key, *body.Label)
	}
	if body.Model != nil {
		h.sessions.UpdateMetadata(r.Context(), key, *body.Model, "", "")
	}
	if len(body.Metadata) > 0 {
		var deleteKeys []string
		filtered := make(map[string]string, len(body.Metadata))
		for k, v := range body.Metadata {
			if k == "" {
				continue
			}
			if v == "" {
				deleteKeys = append(deleteKeys, k)
				continue
			}
			filtered[k] = v
		}
		if len(filtered) > 0 {
			h.sessions.SetSessionMetadata(r.Context(), key, filtered)
		}
		if len(deleteKeys) > 0 {
			h.sessions.DeleteSessionMetadataKeys(r.Context(), key, deleteKeys)
		}
	}
	if err := h.sessions.Save(r.Context(), key); err != nil {
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, err.Error())
		return
	}

	payload := map[string]string{"sessionKey": key, "userId": store.UserIDFromContext(r.Context())}
	if body.Label != nil {
		payload["label"] = *body.Label
	}
	bus.BroadcastForTenant(h.msgBus, protocol.EventSessionUpdated, store.TenantIDFromContext(r.Context()), payload)
	emitAudit(h.msgBus, r, "session.patched", "session", key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": key})
}

func (h *SessionsHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	key := r.PathValue("key")
	allowed, exists := sessionops.CanAccessSession(
		r.Context(),
		h.sessions,
		permissions.Role(store.RoleFromContext(r.Context())),
		h.cfg.Gateway.OwnerIDs,
		store.UserIDFromContext(r.Context()),
		key,
	)
	if !exists {
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "session", key))
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized, i18n.T(locale, i18n.MsgPermissionDenied, "session"))
		return
	}
	if err := h.sessions.Delete(r.Context(), key); err != nil {
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, err.Error())
		return
	}
	emitAudit(h.msgBus, r, "session.deleted", "session", key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *SessionsHandler) handleReset(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	key := r.PathValue("key")
	allowed, exists := sessionops.CanAccessSession(
		r.Context(),
		h.sessions,
		permissions.Role(store.RoleFromContext(r.Context())),
		h.cfg.Gateway.OwnerIDs,
		store.UserIDFromContext(r.Context()),
		key,
	)
	if !exists {
		writeError(w, http.StatusNotFound, protocol.ErrNotFound, i18n.T(locale, i18n.MsgNotFound, "session", key))
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized, i18n.T(locale, i18n.MsgPermissionDenied, "session"))
		return
	}
	h.sessions.Reset(r.Context(), key)
	emitAudit(h.msgBus, r, "session.reset", "session", key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
