package tools

import (
	"encoding/json"
	"maps"
	"slices"
)

type ToolScope string

const (
	ToolScopeWorkspace      ToolScope = "workspace"
	ToolScopeCurrentChat    ToolScope = "current-chat"
	ToolScopeCrossSession   ToolScope = "cross-session"
	ToolScopeBackground     ToolScope = "background"
	ToolScopeExternal       ToolScope = "external-service"
	ToolScopeDiscovery      ToolScope = "discovery"
	ToolScopeRuntime        ToolScope = "runtime"
	ToolScopeKnowledgeStore ToolScope = "knowledge-store"
)

type ToolExecutionMode string

const (
	ToolExecutionDirect        ToolExecutionMode = "direct"
	ToolExecutionDiscoveryOnly ToolExecutionMode = "discovery-only"
)

// ToolDescriptor is the single source of truth for built-in tool semantics.
// It is reused by prompt construction, builtin tool seed data, and API/UI metadata.
type ToolDescriptor struct {
	Name          string
	DisplayName   string
	Description   string
	PromptSummary string
	Category      string
	Requires      []string
	ConfigHint    string
	Scope         ToolScope
	ExecutionMode ToolExecutionMode
	Capabilities  []ToolCapability
}

func (d ToolDescriptor) MetadataJSON() json.RawMessage {
	meta := map[string]any{
		"canonical_name": d.Name,
		"aliases":        ToolAliasList(d.Name),
		"capabilities":   capabilityStrings(d.Capabilities),
		"runtime": map[string]any{
			"available":      true,
			"callable":       true,
			"scope":          d.Scope,
			"execution_mode": d.ExecutionMode,
		},
	}
	if d.ConfigHint != "" {
		meta["config_hint"] = d.ConfigHint
	}
	raw, _ := json.Marshal(meta)
	return raw
}

func capabilityStrings(caps []ToolCapability) []string {
	if len(caps) == 0 {
		return nil
	}
	out := make([]string, 0, len(caps))
	for _, cap := range caps {
		out = append(out, string(cap))
	}
	slices.Sort(out)
	return out
}

var legacyToolAliasMap = map[string]string{
	"bash":        "exec",
	"apply-patch": "apply_patch",
	"edit_file":   "edit",
}

var compatibilityToolAliasMap = map[string]string{
	"Read":          "read_file",
	"Write":         "write_file",
	"Edit":          "edit",
	"Bash":          "exec",
	"WebFetch":      "web_fetch",
	"WebSearch":     "web_search",
	"Skill":         "use_skill",
	"install_skill": "publish_skill",
	"ToolSearch":    "mcp_tool_search",
}

func LegacyToolAliases() map[string]string {
	out := make(map[string]string, len(legacyToolAliasMap))
	maps.Copy(out, legacyToolAliasMap)
	return out
}

func ClaudeCodeToolAliases() map[string]string {
	out := make(map[string]string, len(compatibilityToolAliasMap))
	maps.Copy(out, compatibilityToolAliasMap)
	return out
}

func RuntimeToolAliases() map[string]string {
	out := make(map[string]string, len(legacyToolAliasMap)+len(compatibilityToolAliasMap))
	maps.Copy(out, legacyToolAliasMap)
	maps.Copy(out, compatibilityToolAliasMap)
	return out
}

func ToolAliasList(canonical string) []string {
	aliases := make([]string, 0, 4)
	for alias, target := range RuntimeToolAliases() {
		if target == canonical {
			aliases = append(aliases, alias)
		}
	}
	slices.Sort(aliases)
	return aliases
}

func CanonicalToolName(name string) string {
	if canonical, ok := RuntimeToolAliases()[name]; ok {
		return canonical
	}
	return name
}

var toolCatalog = map[string]ToolDescriptor{
	"read_file": {
		Name:          "read_file",
		DisplayName:   "Read File",
		Description:   "Read the contents of a file from the agent's workspace by path.",
		PromptSummary: "Read file contents only. Use for direct evidence, not mutation.",
		Category:      "filesystem",
		Scope:         ToolScopeWorkspace,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"write_file": {
		Name:          "write_file",
		DisplayName:   "Write File",
		Description:   "Write content to a file in the workspace, creating directories as needed.",
		PromptSummary: "Create or fully rewrite a file. Use edit for targeted patches.",
		Category:      "filesystem",
		Scope:         ToolScopeWorkspace,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"list_files": {
		Name:          "list_files",
		DisplayName:   "List Files",
		Description:   "List files and directories in a given path within the workspace.",
		PromptSummary: "List workspace paths and names only; it does not read file contents.",
		Category:      "filesystem",
		Scope:         ToolScopeWorkspace,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"edit": {
		Name:          "edit",
		DisplayName:   "Edit File",
		Description:   "Apply targeted search-and-replace edits to existing files without rewriting the entire file.",
		PromptSummary: "Patch the smallest safe snippet in an existing file.",
		Category:      "filesystem",
		Scope:         ToolScopeWorkspace,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"rollback_change": {
		Name:          "rollback_change",
		DisplayName:   "Rollback Change",
		Description:   "Rollback a previously applied write_file or edit mutation by change_id.",
		PromptSummary: "Revert a recorded file mutation when the latest file state still matches that mutation.",
		Category:      "filesystem",
		Scope:         ToolScopeWorkspace,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"exec": {
		Name:          "exec",
		DisplayName:   "Execute Command",
		Description:   "Execute a shell command in the workspace and return stdout/stderr.",
		PromptSummary: "Shell fallback for build, test, and system tasks when no dedicated tool fits.",
		Category:      "runtime",
		ConfigHint:    "Config → Tools → Exec Approval",
		Scope:         ToolScopeRuntime,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"python3": {
		Name:          "python3",
		DisplayName:   "Python 3",
		Description:   "System Python 3 runtime used by skills, dependency checks, and package helpers.",
		PromptSummary: "Shared Python runtime for workspace automation and skill helpers.",
		Category:      "runtime",
		Scope:         ToolScopeRuntime,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"github-bin": {
		Name:          "github-bin",
		DisplayName:   "GitHub Binaries",
		Description:   "GitHub-installed executables stored under the runtime data directory.",
		PromptSummary: "Shared runtime binaries available in the workspace environment.",
		Category:      "runtime",
		Scope:         ToolScopeRuntime,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"web_search": {
		Name:          "web_search",
		DisplayName:   "Web Search",
		Description:   "Search the web for information using a search engine such as Brave or DuckDuckGo.",
		PromptSummary: "Search the public web for current information.",
		Category:      "web",
		ConfigHint:    "Config → Tools → Web Search",
		Scope:         ToolScopeExternal,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"web_fetch": {
		Name:          "web_fetch",
		DisplayName:   "Web Fetch",
		Description:   "Fetch a web page or API endpoint and extract its text content.",
		PromptSummary: "Fetch and extract a specific URL or API endpoint.",
		Category:      "web",
		Scope:         ToolScopeExternal,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"memory_list": {
		Name:          "memory_list",
		DisplayName:   "Memory List",
		Description:   "List documents in the current shared memory namespace.",
		PromptSummary: "List durable memory documents only.",
		Category:      "memory",
		Requires:      []string{"memory"},
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"memory_search": {
		Name:          "memory_search",
		DisplayName:   "Memory Search",
		Description:   "Search prior conversations, user preferences, decisions, and todos in long-term memory.",
		PromptSummary: "Use for prior conversations, preferences, decisions, and todos. Search once; do not cascade endlessly if nothing relevant is found.",
		Category:      "memory",
		Requires:      []string{"memory"},
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"memory_get": {
		Name:          "memory_get",
		DisplayName:   "Memory Get",
		Description:   "Retrieve a specific memory document by its file path.",
		PromptSummary: "Open a specific durable memory document returned by memory search or listing.",
		Category:      "memory",
		Requires:      []string{"memory"},
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"memory_put": {
		Name:          "memory_put",
		DisplayName:   "Memory Put",
		Description:   "Create or update a memory document and reindex it.",
		PromptSummary: "Persist durable notes or updated memory documents.",
		Category:      "memory",
		Requires:      []string{"memory"},
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"memory_delete": {
		Name:          "memory_delete",
		DisplayName:   "Memory Delete",
		Description:   "Delete a memory document from the shared memory namespace.",
		PromptSummary: "Delete obsolete durable memory documents.",
		Category:      "memory",
		Requires:      []string{"memory"},
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"memory_expand": {
		Name:          "memory_expand",
		DisplayName:   "Memory Expand",
		Description:   "Load the full episodic summary for a memory search result by ID.",
		PromptSummary: "Expand an episodic memory result into the full session summary.",
		Category:      "memory",
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"knowledge_graph_search": {
		Name:          "knowledge_graph_search",
		DisplayName:   "Knowledge Graph Search",
		Description:   "Search people, projects, organizations, and their relationships in the knowledge graph.",
		PromptSummary: "Use for people, projects, organizations, and relationships rather than prior chat recall.",
		Category:      "memory",
		Requires:      []string{"knowledge_graph"},
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"vault_search": {
		Name:          "vault_search",
		DisplayName:   "Vault Search",
		Description:   "Search documents and indexed knowledge sources in the vault.",
		PromptSummary: "Use for documents, notes, and imported knowledge. Follow the source-specific IDs in the results.",
		Category:      "memory",
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"vault_read": {
		Name:          "vault_read",
		DisplayName:   "Vault Read",
		Description:   "Read the full content of a vault document by its document ID.",
		PromptSummary: "Read the full text of a vault document returned by vault_search.",
		Category:      "memory",
		Scope:         ToolScopeKnowledgeStore,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"browser": {
		Name:          "browser",
		DisplayName:   "Browser",
		Description:   "Automate browser interactions such as navigation, clicks, forms, and screenshots.",
		PromptSummary: "Use for interactive page navigation, clicking, typing, or screenshots when search/fetch is not enough.",
		Category:      "browser",
		ConfigHint:    "Config → Tools → Browser",
		Requires:      []string{"browser"},
		Scope:         ToolScopeExternal,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"sessions_list": {
		Name:          "sessions_list",
		DisplayName:   "List Sessions",
		Description:   "List active chat sessions across all channels.",
		PromptSummary: "List active chat sessions for this agent.",
		Category:      "sessions",
		Scope:         ToolScopeCrossSession,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"session_status": {
		Name:          "session_status",
		DisplayName:   "Session Status",
		Description:   "Get the current status and metadata of a specific chat session.",
		PromptSummary: "Inspect the current state of a specific session.",
		Category:      "sessions",
		Scope:         ToolScopeCrossSession,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"sessions_history": {
		Name:          "sessions_history",
		DisplayName:   "Session History",
		Description:   "Retrieve the message history of a specific chat session.",
		PromptSummary: "Read the message history of another session.",
		Category:      "sessions",
		Scope:         ToolScopeCrossSession,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"sessions_send": {
		Name:          "sessions_send",
		DisplayName:   "Send to Session",
		Description:   "Send a message to another active chat session on behalf of the agent.",
		PromptSummary: "Send a message into another active session.",
		Category:      "sessions",
		Scope:         ToolScopeCrossSession,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"message": {
		Name:          "message",
		DisplayName:   "Message",
		Description:   "Send a proactive message to a user on a connected channel.",
		PromptSummary: "Send a proactive outbound message; do not use it as a normal reply unless forwarding is required.",
		Category:      "messaging",
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"send_file": {
		Name:          "send_file",
		DisplayName:   "Send File",
		Description:   "Send an existing workspace file as an attachment in the current chat.",
		PromptSummary: "Send an existing file as an attachment without modifying it.",
		Category:      "messaging",
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"skill_search": {
		Name:          "skill_search",
		DisplayName:   "Skill Search",
		Description:   "Search for available skills by keyword or description to find relevant capabilities.",
		PromptSummary: "Discovery only. Search once for a clearly relevant skill, then read at most one SKILL.md.",
		Category:      "skills",
		Scope:         ToolScopeDiscovery,
		ExecutionMode: ToolExecutionDiscoveryOnly,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"use_skill": {
		Name:          "use_skill",
		DisplayName:   "Use Skill",
		Description:   "Activate a skill after it has been selected and its instructions have been read.",
		PromptSummary: "Use a skill only after selecting it and reading its SKILL.md.",
		Category:      "skills",
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"publish_skill": {
		Name:          "publish_skill",
		DisplayName:   "Publish Skill",
		Description:   "Register or install a finished skill directory so it becomes shared and searchable.",
		PromptSummary: "Install a finished skill directory so it becomes shared and searchable.",
		Category:      "skills",
		Scope:         ToolScopeBackground,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"skill_manage": {
		Name:          "skill_manage",
		DisplayName:   "Skill Manager",
		Description:   "Create, patch, or delete skills from conversation experience.",
		PromptSummary: "Create, patch, or delete reusable skills when the workflow is worth keeping.",
		Category:      "skills",
		Scope:         ToolScopeBackground,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"read_image": {
		Name:          "read_image",
		DisplayName:   "Read Image",
		Description:   "Analyze images using a vision-capable provider.",
		PromptSummary: "Analyze an image attachment or file.",
		Category:      "media",
		Requires:      []string{"vision_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"read_document": {
		Name:          "read_document",
		DisplayName:   "Read Document",
		Description:   "Analyze documents such as PDF, Word, Excel, PowerPoint, or CSV files.",
		PromptSummary: "Analyze an attached document or office file.",
		Category:      "media",
		Requires:      []string{"document_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"create_image": {
		Name:          "create_image",
		DisplayName:   "Create Image",
		Description:   "Generate images from text prompts using an image generation provider.",
		PromptSummary: "Generate an image from a text prompt.",
		Category:      "media",
		Requires:      []string{"image_gen_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"read_audio": {
		Name:          "read_audio",
		DisplayName:   "Read Audio",
		Description:   "Analyze audio files such as speech, music, or sound effects.",
		PromptSummary: "Analyze an audio file or voice message.",
		Category:      "media",
		Requires:      []string{"audio_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"read_video": {
		Name:          "read_video",
		DisplayName:   "Read Video",
		Description:   "Analyze video files using a video-capable provider.",
		PromptSummary: "Analyze a video attachment or file.",
		Category:      "media",
		Requires:      []string{"video_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"create_video": {
		Name:          "create_video",
		DisplayName:   "Create Video",
		Description:   "Generate videos from text descriptions using AI.",
		PromptSummary: "Generate a video from a text description.",
		Category:      "media",
		Requires:      []string{"video_gen_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"create_audio": {
		Name:          "create_audio",
		DisplayName:   "Create Audio",
		Description:   "Generate music or sound effects from text descriptions using AI.",
		PromptSummary: "Generate music or sound effects from a text description.",
		Category:      "media",
		Requires:      []string{"audio_gen_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"tts": {
		Name:          "tts",
		DisplayName:   "Text to Speech",
		Description:   "Convert text to natural-sounding speech audio.",
		PromptSummary: "Convert text into spoken audio.",
		Category:      "media",
		ConfigHint:    "Config → TTS",
		Requires:      []string{"tts_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"stt": {
		Name:          "stt",
		DisplayName:   "Speech-to-Text",
		Description:   "Transcribe voice or audio messages to text.",
		PromptSummary: "Transcribe speech or audio into text.",
		Category:      "media",
		ConfigHint:    "Config → Audio → STT",
		Requires:      []string{"stt_provider"},
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"datetime": {
		Name:          "datetime",
		DisplayName:   "DateTime",
		Description:   "Get the current date and time with timezone handling.",
		PromptSummary: "Get the current date or time with timezone handling.",
		Category:      "runtime",
		Scope:         ToolScopeRuntime,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"cron": {
		Name:          "cron",
		DisplayName:   "Cron",
		Description:   "Manage scheduled jobs and reminders.",
		PromptSummary: "Create or manage scheduled jobs and reminders.",
		Category:      "automation",
		Scope:         ToolScopeBackground,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating, CapAsync},
	},
	"heartbeat": {
		Name:          "heartbeat",
		DisplayName:   "Heartbeat",
		Description:   "Run periodic background monitoring and follow-up checks.",
		PromptSummary: "Periodic background monitoring and follow-up checks.",
		Category:      "automation",
		Scope:         ToolScopeBackground,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating, CapAsync},
	},
	"delegate": {
		Name:          "delegate",
		DisplayName:   "Delegate",
		Description:   "Delegate a task to a linked agent and collect the result.",
		PromptSummary: "Delegate a task to another linked agent.",
		Category:      "team",
		Scope:         ToolScopeBackground,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating, CapAsync},
	},
	"team_tasks": {
		Name:          "team_tasks",
		DisplayName:   "Team Tasks",
		Description:   "Track team tasks, dependencies, and execution status.",
		PromptSummary: "Track team tasks, dependencies, and execution status.",
		Category:      "team",
		Scope:         ToolScopeBackground,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating, CapAsync},
	},
	"create_forum_topic": {
		Name:          "create_forum_topic",
		DisplayName:   "Create Forum Topic",
		Description:   "Create a forum topic in a Telegram supergroup.",
		PromptSummary: "Create a forum topic in the current Telegram supergroup.",
		Category:      "messaging",
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapMutating},
	},
	"list_group_members": {
		Name:          "list_group_members",
		DisplayName:   "List Group Members",
		Description:   "List members of the current group chat.",
		PromptSummary: "List members of the current group chat.",
		Category:      "messaging",
		Scope:         ToolScopeCurrentChat,
		ExecutionMode: ToolExecutionDirect,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
	"mcp_tool_search": {
		Name:          "mcp_tool_search",
		DisplayName:   "MCP Tool Search",
		Description:   "Discover external MCP tools by keyword without executing them.",
		PromptSummary: "Discovery only. Search extra MCP tools when no core tool covers the task.",
		Category:      "skills",
		Scope:         ToolScopeDiscovery,
		ExecutionMode: ToolExecutionDiscoveryOnly,
		Capabilities:  []ToolCapability{CapReadOnly},
	},
}

var builtinToolSeedOrder = []string{
	"read_file", "write_file", "list_files", "edit", "rollback_change",
	"exec", "python3", "github-bin",
	"web_search", "web_fetch",
	"memory_list", "memory_search", "memory_get", "memory_put", "memory_delete", "knowledge_graph_search",
	"read_image", "read_document", "create_image", "read_audio", "read_video", "create_video", "create_audio", "tts", "stt",
	"browser",
	"sessions_list", "session_status", "sessions_history", "sessions_send",
	"message", "send_file",
	"skill_search", "use_skill", "publish_skill", "skill_manage",
}

func ToolDescriptorByName(name string) (ToolDescriptor, bool) {
	desc, ok := toolCatalog[name]
	return desc, ok
}

func ToolPromptSummary(name string) string {
	if desc, ok := ToolDescriptorByName(name); ok {
		if desc.PromptSummary != "" {
			return desc.PromptSummary
		}
		return desc.Description
	}
	return ""
}

func BuiltinToolSeedDescriptors() []ToolDescriptor {
	out := make([]ToolDescriptor, 0, len(builtinToolSeedOrder))
	for _, name := range builtinToolSeedOrder {
		if desc, ok := toolCatalog[name]; ok {
			out = append(out, desc)
		}
	}
	return out
}
