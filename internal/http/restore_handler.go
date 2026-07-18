package http

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/backup"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/i18n"
	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

// RestoreHandler handles the POST /v1/system/restore endpoint.
type RestoreHandler struct {
	cfg     *config.Config
	dsn     string
	isOwner func(string) bool
}

// NewRestoreHandler creates a handler for system restore endpoints.
func NewRestoreHandler(cfg *config.Config, dsn string, isOwner func(string) bool) *RestoreHandler {
	return &RestoreHandler{cfg: cfg, dsn: dsn, isOwner: isOwner}
}

// RegisterRoutes registers the restore route on the given mux.
func (h *RestoreHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/system/restore",
		requireAuth(permissions.RoleAdmin, h.handleRestore))
	mux.HandleFunc("GET /v1/system/restore/files",
		requireAuth(permissions.RoleAdmin, h.handleListFiles))
}

type restoreArchiveInfo struct {
	FileName      string `json:"file_name"`
	SizeBytes     int64  `json:"size_bytes"`
	ModifiedAt    string `json:"modified_at"`
	CreatedAt     string `json:"created_at,omitempty"`
	CreatedBy     string `json:"created_by,omitempty"`
	SchemaVersion int    `json:"schema_version,omitempty"`
}

func (h *RestoreHandler) handleListFiles(w http.ResponseWriter, r *http.Request) {
	userID := store.UserIDFromContext(r.Context())
	locale := extractLocale(r)

	if !h.isOwnerUser(userID) {
		slog.Warn("security.restore_owner_denied", "user_id", userID, "path", r.URL.Path)
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized,
			i18n.T(locale, i18n.MsgNoAccess, "system restore files"))
		return
	}

	dir := backup.ResolveSystemBackupDir(h.cfg.Backup.OutputDir)
	entries, err := backup.ListSystemArchives(dir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, err.Error())
		return
	}

	out := make([]restoreArchiveInfo, 0, len(entries))
	for _, path := range entries {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		manifest, err := backup.ValidateSystemArchive(path)
		if err != nil {
			continue
		}
		out = append(out, restoreArchiveInfo{
			FileName:      filepath.Base(path),
			SizeBytes:     info.Size(),
			ModifiedAt:    info.ModTime().UTC().Format(time.RFC3339),
			CreatedAt:     manifest.CreatedAt,
			CreatedBy:     manifest.CreatedBy,
			SchemaVersion: manifest.SchemaVersion,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out, "output_dir": dir})
}

// handleRestore accepts a tar.gz archive selected from the backup directory and streams restore progress via SSE.
// Query params: file=<name>, skip_db=true, skip_files=true, dry_run=true
func (h *RestoreHandler) handleRestore(w http.ResponseWriter, r *http.Request) {
	userID := store.UserIDFromContext(r.Context())
	locale := extractLocale(r)

	if !h.isOwnerUser(userID) {
		slog.Warn("security.restore_owner_denied", "user_id", userID)
		writeError(w, http.StatusForbidden, protocol.ErrUnauthorized,
			i18n.T(locale, i18n.MsgNoAccess, "system restore"))
		return
	}

	if !backup.TryStartOperation() {
		writeError(w, http.StatusConflict, protocol.ErrFailedPrecondition, "a backup or restore operation is already in progress")
		return
	}
	defer backup.EndOperation()

	q := r.URL.Query()
	fileName := q.Get("file")
	skipDB := q.Get("skip_db") == "true" || q.Get("skip_db") == "1"
	skipFiles := q.Get("skip_files") == "true" || q.Get("skip_files") == "1"
	dryRun := q.Get("dry_run") == "true" || q.Get("dry_run") == "1"

	dir := backup.ResolveSystemBackupDir(h.cfg.Backup.OutputDir)
	var archivePath string
	var err error
	if fileName != "" {
		archivePath = filepath.Join(dir, filepath.Base(fileName))
	} else {
		archivePath, err = backup.LatestSystemArchive(dir)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, err.Error())
		return
	}

	if _, err := backup.ValidateSystemArchive(archivePath); err != nil {
		writeError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, err.Error())
		return
	}

	// Switch to SSE for progress streaming.
	flusher := initSSE(w)
	if flusher == nil {
		writeError(w, http.StatusInternalServerError, protocol.ErrInternal, "streaming not supported")
		return
	}

	opts := backup.RestoreOptions{
		ArchivePath:   archivePath,
		DSN:           h.dsn,
		DataDir:       h.cfg.ResolvedDataDir(),
		WorkspacePath: h.cfg.WorkspacePath(),
		DryRun:        dryRun,
		SkipDB:        skipDB,
		SkipFiles:     skipFiles,
		Force:         true, // HTTP caller already authenticated as owner/admin
		ProgressFn: func(phase, detail string) {
			sendSSE(w, flusher, "progress", ProgressEvent{Phase: phase, Status: "running", Detail: detail})
		},
	}

	result, runErr := backup.Restore(r.Context(), opts)
	if runErr != nil {
		slog.Error("system.restore.sse", "error", runErr, "user", userID)
		sendSSE(w, flusher, "error", ProgressEvent{
			Phase:  "restore",
			Status: "error",
			Detail: runErr.Error(),
		})
		return
	}

	sendSSE(w, flusher, "complete", map[string]any{
		"manifest_version":  result.ManifestVersion,
		"schema_version":    result.SchemaVersion,
		"database_restored": result.DatabaseRestored,
		"files_extracted":   result.FilesExtracted,
		"bytes_extracted":   result.BytesExtracted,
		"warnings":          result.Warnings,
		"dry_run":           dryRun,
	})
}

// isOwnerUser returns true if userID belongs to a configured system owner.
func (h *RestoreHandler) isOwnerUser(userID string) bool {
	return userID != "" && h.isOwner != nil && h.isOwner(userID)
}

// copyWithLimit copies at most limit bytes from src to dst.
// Returns an error if the source exceeds limit.
func copyWithLimit(dst io.Writer, src io.Reader, limit int64) (int64, error) {
	n, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return n, err
	}
	if n > limit {
		return n, fmt.Errorf("upload exceeds %s limit", formatBytes(limit))
	}
	return n, nil
}

// formatBytes formats a byte count as a human-readable string.
func formatBytes(b int64) string {
	if b >= 1<<30 {
		return strconv.FormatInt(b>>30, 10) + " GB"
	}
	return strconv.FormatInt(b>>20, 10) + " MB"
}
