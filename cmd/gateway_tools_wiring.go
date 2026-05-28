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
	for alias, canonical := range tools.LegacyToolAliases() {
		toolsReg.RegisterAlias(alias, canonical)
	}

	// Register Claude Code tool aliases so Claude Code skills work without modification.
	for alias, canonical := range map[string]string{
		"Read":          "read_file",
		"Write":         "write_file",
		"Edit":          "edit",
		"Bash":          "exec",
		"WebFetch":      "web_fetch",
		"WebSearch":     "web_search",
		"Skill":         "use_skill",
		"install_skill": "publish_skill",
		"ToolSearch":    "mcp_tool_search",
	} {
		toolsReg.RegisterAlias(alias, canonical)
	}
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

	if readTool, ok := toolsReg.Get("read_file"); ok {
		if pa, ok := readTool.(tools.PathAllowable); ok {
			pa.AllowPaths(skillsAllowPaths...)
			pa.AllowPaths(filepath.Join(dataDir, "cli-workspaces"))
			pa.AllowPaths(userAllowPaths...)
		}
	}
	if listTool, ok := toolsReg.Get("list_files"); ok {
		if pa, ok := listTool.(tools.PathAllowable); ok {
			pa.AllowPaths(skillsAllowPaths...)
			pa.AllowPaths(userAllowPaths...)
		}
	}
	// Write and edit tools also get user-configured allowed paths for cross-drive access.
	if writeTool, ok := toolsReg.Get("write_file"); ok {
		if pa, ok := writeTool.(tools.PathAllowable); ok {
			pa.AllowPaths(userAllowPaths...)
		}
	}
	if editTool, ok := toolsReg.Get("edit"); ok {
		if pa, ok := editTool.(tools.PathAllowable); ok {
			pa.AllowPaths(userAllowPaths...)
		}
	}
	if sendFileTool, ok := toolsReg.Get("send_file"); ok {
		if pa, ok := sendFileTool.(tools.PathAllowable); ok {
			pa.AllowPaths(skillsAllowPaths...)
			pa.AllowPaths(userAllowPaths...)
		}
	}

	// Memory tools are PG-backed; always available.
	hasMemory = true

	// Wire SessionStoreAware + BusAware on session tools
	for _, name := range []string{"sessions_list", "session_status", "sessions_history", "sessions_send"} {
		if t, ok := toolsReg.Get(name); ok {
			if sa, ok := t.(tools.SessionStoreAware); ok {
				sa.SetSessionStore(pgStores.Sessions)
			}
			if ba, ok := t.(tools.BusAware); ok {
				ba.SetMessageBus(msgBus)
			}
		}
	}
	// Wire BusAware on message tool
	if t, ok := toolsReg.Get("message"); ok {
		if ba, ok := t.(tools.BusAware); ok {
			ba.SetMessageBus(msgBus)
		}
	}

	// Remove disallowed modules from the runtime surface.
	// Keep the tool instances registered so dependent code does not panic,
	// but exclude them from listing and execution.
	for _, name := range []string{"cron", "heartbeat", "team_tasks"} {
		toolsReg.Disable(name)
	}

	return hasMemory
}
