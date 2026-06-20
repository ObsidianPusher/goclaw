package cmd

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
)

// wireExtraTools registers session, message tools and aliases
// onto the tool registry after setupToolRegistry() and setupSkillsSystem() have run.
// Returns the hasMemory flag.
func wireExtraTools(
	pgStores *store.Stores,
	toolsReg *tools.Registry,
	msgBus *bus.MessageBus,
	workspace string,
	dataDir string,
	cfg *config.Config,
	agentCfg config.AgentDefaults,
) (hasMemory bool) {
	// web_search: tenant-scoped resolve requires stores + msgBus — register here.
	toolsReg.Register(tools.NewWebSearchTool(pgStores.ConfigSecrets, msgBus))
	slog.Info("web_search tool registered (tenant-scoped resolve)")

	// DateTime tool (precise time for memory timestamps, etc.)
	toolsReg.Register(tools.NewDateTimeTool())

	// Session tools (list, status, history, send)
	toolsReg.Register(tools.NewSessionsListTool())
	toolsReg.Register(tools.NewSessionStatusTool())
	toolsReg.Register(tools.NewSessionsHistoryTool())
	toolsReg.Register(tools.NewSessionsSendTool())

	// Message tool (send to channels)
	toolsReg.Register(tools.NewMessageTool(workspace, agentCfg.RestrictToWorkspace))
	// Send file tool (deliver existing workspace file as attachment)
	toolsReg.Register(tools.NewSendFileTool(workspace, agentCfg.RestrictToWorkspace))
	// Group members tool (list members in group chats)
	toolsReg.Register(tools.NewListGroupMembersTool())
	slog.Info("session + message + send_file tools registered")

	// Register legacy tool aliases (backward-compat names from policy.go).
	registerToolAliases(toolsReg, tools.LegacyToolAliases())

	// Register Claude Code tool aliases so Claude Code skills work without modification.
	registerToolAliases(toolsReg, map[string]string{
		"Read":          "read_file",
		"Write":         "write_file",
		"Edit":          "edit",
		"Bash":          "exec",
		"WebFetch":      "web_fetch",
		"WebSearch":     "web_search",
		"Skill":         "use_skill",
		"install_skill": "publish_skill",
		"ToolSearch":    "mcp_tool_search",
	})
	slog.Info("tool aliases registered", "count", len(toolsReg.Aliases()))

	// Allow read_file and list_files to access skills directories and CLI workspaces.
	homeDir, _ := os.UserHomeDir()
	skillsAllowPaths := []string{cfg.ResolvedGlobalSkillsDir(), cfg.ResolvedBuiltinSkillsDir(), filepath.Join(dataDir, "tenants")}
	if homeDir != "" {
		skillsAllowPaths = append(skillsAllowPaths, filepath.Join(homeDir, ".agents", "skills"))
	}
	if pgStores.Skills != nil {
		skillsAllowPaths = append(skillsAllowPaths, pgStores.Skills.Dirs()...)
	}
	// Expand user-configured allowed paths (for cross-drive access on Windows).
	// These paths are validated per-request in resolvePath for tenant isolation.
	var userAllowPaths []string
	for _, p := range agentCfg.AllowedPaths {
		expanded := config.ExpandHome(p)
		if expanded != "" {
			userAllowPaths = append(userAllowPaths, expanded)
		}
	}

	bindPathAllowableTools(toolsReg, []string{"read_file"}, append(append([]string{}, skillsAllowPaths...), filepath.Join(dataDir, "cli-workspaces"))...)
	bindPathAllowableTools(toolsReg, []string{"list_files"}, skillsAllowPaths...)
	bindPathAllowableTools(toolsReg, []string{"write_file", "edit"}, userAllowPaths...)
	bindPathAllowableTools(toolsReg, []string{"send_file"}, append(append([]string{}, skillsAllowPaths...), userAllowPaths...)...)

	// Memory tools are PG-backed; always available.
	hasMemory = true

	// Wire SessionStoreAware + BusAware on session tools
	bindSessionAndBusTools(toolsReg, []string{"sessions_list", "session_status", "sessions_history", "sessions_send"}, pgStores.Sessions, msgBus)
	bindSessionAndBusTools(toolsReg, []string{"message"}, nil, msgBus)

	// Remove disallowed modules from the runtime surface.
	// Keep the tool instances registered so dependent code does not panic,
	// but exclude them from listing and execution.
	for _, name := range []string{"cron", "heartbeat", "team_tasks"} {
		toolsReg.Disable(name)
	}

	return hasMemory
}
