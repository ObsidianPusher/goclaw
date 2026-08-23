package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/channels/media"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/sessions"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/workspace"
)

const (
	// maxUploadSize is the default max upload size (50MB).
	maxUploadSize int64 = 50 * 1024 * 1024
)

// MediaUploadHandler handles media file uploads for chat clients.
// Files are written directly into the resolved agent workspace so the agent can
// access them immediately on the next turn.
type MediaUploadHandler struct {
	sessions  store.SessionStore
	agents    store.AgentStore
	teams     store.TeamStore
	workspace string
	dataDir   string
}

// NewMediaUploadHandler creates a media upload handler.
func NewMediaUploadHandler(sessions store.SessionStore, agents store.AgentStore, teams store.TeamStore, workspacePath, dataDir string) *MediaUploadHandler {
	return &MediaUploadHandler{
		sessions:  sessions,
		agents:    agents,
		teams:     teams,
		workspace: workspacePath,
		dataDir:   dataDir,
	}
}

// RegisterRoutes registers the upload endpoint.
func (h *MediaUploadHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/media/upload", h.auth(h.handleUpload))
}

func (h *MediaUploadHandler) auth(next http.HandlerFunc) http.HandlerFunc {
	return requireAuth("", next)
}

func (h *MediaUploadHandler) handleUpload(w http.ResponseWriter, r *http.Request) {
	locale := extractLocale(r)
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgFileTooLarge)})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgMissingFileField)})
		return
	}
	defer file.Close()

	agentKey := strings.TrimSpace(r.FormValue("agentId"))
	sessionKey := strings.TrimSpace(r.FormValue("sessionKey"))
	channel := strings.TrimSpace(r.FormValue("channel"))
	if channel == "" {
		channel = "ws"
	}
	userID := store.UserIDFromContext(ctx)
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgUserIDRequired)})
		return
	}

	origName := sanitizeUploadFilename(header.Filename)
	if origName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgInvalidFilename)})
		return
	}

	workspaceRoot, relativeBase, err := h.resolveUploadWorkspace(ctx, agentKey, sessionKey, userID, channel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if sessionKey != "" && h.sessions != nil {
		h.sessions.SetSessionMetadata(ctx, sessionKey, map[string]string{
			store.SessionMetadataKeyWorkspacePath: workspaceRoot,
		})
		_ = h.sessions.Save(ctx, sessionKey)
	}

	uploadsDir := filepath.Join(workspaceRoot, ".uploads")
	if err := os.MkdirAll(uploadsDir, 0755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": i18n.T(locale, i18n.MsgInternalError, "failed to create upload directory")})
		return
	}
	if fi, err := os.Lstat(uploadsDir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": i18n.T(locale, i18n.MsgInvalidPath)})
		return
	}

	ext := filepath.Ext(origName)
	stem := strings.TrimSuffix(origName, ext)
	if stem == "" {
		stem = "upload"
	}
	if ext == "" {
		ext = ".bin"
	}
	name := fmt.Sprintf("%s-%s%s", stem, uuid.NewString()[:8], ext)
	dstPath := filepath.Join(uploadsDir, name)
	if err := writeUploadedFile(dstPath, file); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": i18n.T(locale, i18n.MsgInternalError, "failed to save file")})
		return
	}

	relativePath := filepath.ToSlash(filepath.Join(relativeBase, name))
	downloadURL := SignMediaPathWithWorkspace(relativePath, workspaceRoot, FileSigningKey())
	mimeType := media.DetectMIMEType(origName)

	writeJSON(w, http.StatusOK, map[string]any{
		"path":          dstPath,
		"relative_path": relativePath,
		"download_url":  downloadURL,
		"mime_type":     mimeType,
		"filename":      origName,
		"size":          fileSize(dstPath),
	})
}

func (h *MediaUploadHandler) resolveUploadWorkspace(ctx context.Context, agentKey, sessionKey, userID, channel string) (workspaceRoot string, relativeBase string, err error) {
	// Prefer an already resolved session workspace so follow-up uploads land
	// in the same filesystem tree as the active conversation.
	if sessionKey != "" && h.sessions != nil {
		if sess := h.sessions.Get(ctx, sessionKey); sess != nil {
			if sess.UserID != "" && sess.UserID != userID {
				return "", "", fmt.Errorf("session does not belong to the current user")
			}
			if sess.Metadata != nil {
				if ws := strings.TrimSpace(sess.Metadata[store.SessionMetadataKeyWorkspacePath]); ws != "" {
					return normalizeWorkspaceRoot(ws)
				}
			}
		}
	}

	if agentKey == "" {
		if parsedAgentKey, _ := sessions.ParseSessionKey(sessionKey); parsedAgentKey != "" {
			agentKey = parsedAgentKey
		}
	}
	if agentKey == "" {
		return "", "", fmt.Errorf("agentId required")
	}
	if h.agents == nil {
		return "", "", fmt.Errorf("agent store unavailable")
	}

	agent, err := h.agents.GetByKey(ctx, agentKey)
	if err != nil {
		return "", "", err
	}

	// Team agents write into the team workspace tree.
	if h.teams != nil {
		if team, teamErr := h.teams.GetTeamForAgent(ctx, agent.ID); teamErr != nil {
			return "", "", teamErr
		} else if team != nil {
			teamCfg := &workspace.TeamWorkspaceConfig{}
			if len(team.Settings) > 0 {
				_ = json.Unmarshal(team.Settings, teamCfg)
			}
			resolver := workspace.NewResolver()
			wc, resolveErr := resolver.Resolve(ctx, workspace.ResolveParams{
				AgentID:    agent.AgentKey,
				AgentType:  agent.AgentType,
				UserID:     userID,
				ChatID:     userID,
				TenantID:   store.TenantIDFromContext(ctx).String(),
				TenantSlug: store.TenantSlugFromContext(ctx),
				PeerKind:   "direct",
				TeamID:     new(team.ID.String()),
				TeamConfig: teamCfg,
				BaseDir:    config.ExpandHome(h.dataDir),
			})
			if resolveErr != nil {
				return "", "", resolveErr
			}
			return normalizeWorkspaceRoot(wc.ActivePath)
		}
	}

	if h.workspace == "" {
		return "", "", fmt.Errorf("workspace not configured")
	}

	_, effectiveWorkspace, err := h.agents.GetOrCreateUserProfile(ctx, agent.ID, userID, h.workspace, channel)
	if err != nil {
		return "", "", err
	}
	return normalizeWorkspaceRoot(effectiveWorkspace)
}

func normalizeWorkspaceRoot(path string) (string, string, error) {
	if path == "" {
		return "", "", fmt.Errorf("workspace not found")
	}
	root := config.NormalizeWorkspacePath(path)
	return root, ".uploads", nil
}

func sanitizeUploadFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = strings.Trim(base, "\x00")
	if base == "" || base == "." || base == "/" {
		return ""
	}
	base = strings.ReplaceAll(base, "\\", "_")
	base = strings.ReplaceAll(base, "/", "_")
	return base
}

func writeUploadedFile(dstPath string, src io.Reader) error {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		_ = os.Remove(dstPath)
		return err
	}
	return nil
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

//go:fix inline
func stringPtr(s string) *string { return new(s) }
