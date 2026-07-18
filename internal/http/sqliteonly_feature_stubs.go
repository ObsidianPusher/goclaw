package http

import (
	"database/sql"
	"net/http"

	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

func writeUnsupportedFeature(w http.ResponseWriter) {
	writeError(w, http.StatusNotImplemented, protocol.ErrUnavailable, "feature not available in sqlite-only mode")
}

func (h *AgentsHandler) handleExportPreview(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleExport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleExportDownload(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleImport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleMergeImport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleTeamExportPreview(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleTeamExport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *AgentsHandler) handleTeamImport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *SkillsHandler) SetDB(db *sql.DB) {}

func (h *SkillsHandler) handleSkillsExportPreview(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *SkillsHandler) handleSkillsExport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *SkillsHandler) handleSkillsImport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *MCPHandler) SetDB(db *sql.DB) {}

func (h *MCPHandler) handleMCPExportPreview(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *MCPHandler) handleMCPExport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}

func (h *MCPHandler) handleMCPImport(w http.ResponseWriter, r *http.Request) {
	writeUnsupportedFeature(w)
}
