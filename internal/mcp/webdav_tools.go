package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/tools"
	"github.com/nextlevelbuilder/goclaw/internal/webdavmount"
)

type webDAVServerSettings struct {
	RequireUserCredentials bool                `json:"require_user_credentials,omitempty"`
	WebDAV                 *webdavmount.Config `json:"webdav,omitempty"`
}

type webDAVTool struct {
	name        string
	description string
	parameters  map[string]any
	execute     func(context.Context, map[string]any) *tools.Result
}

func (t *webDAVTool) Name() string               { return t.name }
func (t *webDAVTool) Description() string        { return t.description }
func (t *webDAVTool) Parameters() map[string]any { return t.parameters }
func (t *webDAVTool) Execute(ctx context.Context, args map[string]any) *tools.Result {
	return t.execute(ctx, args)
}

func parseWebDAVSettings(raw json.RawMessage) (*webDAVServerSettings, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("webdav settings are required")
	}
	var cfg webDAVServerSettings
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("decode settings: %w", err)
	}
	if cfg.WebDAV == nil {
		return nil, fmt.Errorf("webdav settings are required")
	}
	if err := cfg.WebDAV.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func webDAVToolPrefix(serverName, toolPrefix string) string {
	toolPrefix = strings.TrimSpace(toolPrefix)
	serverName = strings.TrimSpace(serverName)
	if toolPrefix != "" {
		if serverName == "" {
			return toolPrefix
		}
		return ensureMCPPrefix(toolPrefix, serverName)
	}
	if serverName == "" {
		return ""
	}
	return ensureMCPPrefix("", serverName)
}

func webDAVRegisteredName(serverName, toolPrefix, toolName string) string {
	if pfx := webDAVToolPrefix(serverName, toolPrefix); pfx != "" {
		return pfx + "__" + toolName
	}
	return toolName
}

func webDAVClientFromSettings(cfg *webDAVServerSettings) (*webdavmount.Client, error) {
	if cfg == nil || cfg.WebDAV == nil {
		return nil, fmt.Errorf("webdav settings are required")
	}
	return webdavmount.NewClient(*cfg.WebDAV)
}

func webDAVToolInfos(serverName, toolPrefix string) []ToolInfo {
	return []ToolInfo{
		{Name: webDAVRegisteredName(serverName, toolPrefix, "list_files"), Description: "List files and directories in the configured WebDAV root"},
		{Name: webDAVRegisteredName(serverName, toolPrefix, "read_file"), Description: "Read a file from the configured WebDAV root"},
		{Name: webDAVRegisteredName(serverName, toolPrefix, "write_file"), Description: "Write content to a file in the configured WebDAV root"},
		{Name: webDAVRegisteredName(serverName, toolPrefix, "edit"), Description: "Edit a file in the configured WebDAV root using exact search-and-replace"},
		{Name: webDAVRegisteredName(serverName, toolPrefix, "delete_file"), Description: "Delete a file from the configured WebDAV root"},
		{Name: webDAVRegisteredName(serverName, toolPrefix, "mkdir"), Description: "Create a directory tree in the configured WebDAV root"},
	}
}

func webDAVToolsFromSettings(serverName, toolPrefix string, settings json.RawMessage) ([]tools.Tool, []ToolInfo, error) {
	cfg, err := parseWebDAVSettings(settings)
	if err != nil {
		return nil, nil, err
	}
	client, err := webDAVClientFromSettings(cfg)
	if err != nil {
		return nil, nil, err
	}

	base := webDAVToolPrefix(serverName, toolPrefix)
	name := func(toolName string) string {
		if base == "" {
			return toolName
		}
		return base + "__" + toolName
	}

	toolsList := []tools.Tool{
		newWebDAVListFilesTool(name("list_files"), client),
		newWebDAVReadFileTool(name("read_file"), client),
		newWebDAVWriteFileTool(name("write_file"), client),
		newWebDAVEditTool(name("edit"), client),
		newWebDAVDeleteFileTool(name("delete_file"), client),
		newWebDAVMkdirTool(name("mkdir"), client),
	}
	return toolsList, webDAVToolInfos(serverName, toolPrefix), nil
}

// DiscoverWebDAVTools returns the fixed WebDAV tool set for UI discovery and test-connection flows.
func DiscoverWebDAVTools(serverName, toolPrefix string, settings json.RawMessage) ([]ToolInfo, error) {
	if _, err := parseWebDAVSettings(settings); err != nil {
		return nil, err
	}
	return webDAVToolInfos(serverName, toolPrefix), nil
}

func newWebDAVListFilesTool(name string, client *webdavmount.Client) tools.Tool {
	return &webDAVTool{
		name:        name,
		description: "List files and directories in the configured WebDAV root",
		parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Directory path relative to the WebDAV root. Omit for the root directory.",
				},
			},
		},
		execute: func(ctx context.Context, args map[string]any) *tools.Result {
			path, _ := args["path"].(string)
			if path == "" {
				path = "."
			}
			entries, err := client.ListFiles(ctx, path)
			if err != nil {
				if os.IsNotExist(err) {
					return tools.SilentResult(fmt.Sprintf("Directory does not exist: %s", path))
				}
				return tools.ErrorResult(fmt.Sprintf("failed to list webdav directory: %v", err))
			}
			var sb strings.Builder
			for _, entry := range entries {
				if entry.IsDir {
					fmt.Fprintf(&sb, "[DIR]  %s/\n", entry.Name)
				} else {
					fmt.Fprintf(&sb, "[FILE] %s (%d bytes)\n", entry.Name, entry.Size)
				}
			}
			return tools.SilentResult(strings.TrimSuffix(sb.String(), "\n"))
		},
	}
}

func newWebDAVReadFileTool(name string, client *webdavmount.Client) tools.Tool {
	return &webDAVTool{
		name:        name,
		description: "Read a file from the configured WebDAV root",
		parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "File path relative to the WebDAV root.",
				},
				"offset": map[string]any{
					"type":        "integer",
					"description": "Start reading from this line number (0-indexed). Defaults to 0.",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "Maximum number of lines to return.",
				},
			},
			"required": []string{"path"},
		},
		execute: func(ctx context.Context, args map[string]any) *tools.Result {
			path, _ := args["path"].(string)
			if path == "" {
				return tools.ErrorResult("path is required")
			}
			data, err := client.ReadFile(ctx, path)
			if err != nil {
				if os.IsNotExist(err) {
					return tools.ErrorResult(fmt.Sprintf("file does not exist: %s", path))
				}
				return tools.ErrorResult(fmt.Sprintf("failed to read webdav file: %v", err))
			}
			return paginateWebDAVContent(string(data), args)
		},
	}
}

func newWebDAVWriteFileTool(name string, client *webdavmount.Client) tools.Tool {
	return &webDAVTool{
		name:        name,
		description: "Write content to a file in the configured WebDAV root",
		parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "File path relative to the WebDAV root.",
				},
				"content": map[string]any{
					"type":        "string",
					"description": "Content to write",
				},
				"append": map[string]any{
					"type":        "boolean",
					"description": "Append instead of overwrite.",
				},
			},
			"required": []string{"path", "content"},
		},
		execute: func(ctx context.Context, args map[string]any) *tools.Result {
			path, _ := args["path"].(string)
			content, _ := args["content"].(string)
			appendMode, _ := args["append"].(bool)
			if path == "" {
				return tools.ErrorResult("path is required")
			}
			if err := client.WriteFile(ctx, path, []byte(content), appendMode); err != nil {
				return tools.ErrorResult(fmt.Sprintf("failed to write webdav file: %v", err))
			}
			verb := "written"
			if appendMode {
				verb = "appended"
			}
			return tools.SilentResult(fmt.Sprintf("WebDAV file %s: %s (%d bytes)", verb, path, len(content)))
		},
	}
}

func newWebDAVEditTool(name string, client *webdavmount.Client) tools.Tool {
	return &webDAVTool{
		name:        name,
		description: "Edit a file in the configured WebDAV root using exact search-and-replace",
		parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "File path relative to the WebDAV root.",
				},
				"old_string": map[string]any{
					"type":        "string",
					"description": "Exact text to find",
				},
				"new_string": map[string]any{
					"type":        "string",
					"description": "Replacement text",
				},
				"replace_all": map[string]any{
					"type":        "boolean",
					"description": "Replace all occurrences",
				},
			},
			"required": []string{"path", "old_string", "new_string"},
		},
		execute: func(ctx context.Context, args map[string]any) *tools.Result {
			path, _ := args["path"].(string)
			oldStr, _ := args["old_string"].(string)
			newStr, _ := args["new_string"].(string)
			replaceAll, _ := args["replace_all"].(bool)
			if path == "" {
				return tools.ErrorResult("path is required")
			}
			if oldStr == "" {
				return tools.ErrorResult("old_string is required")
			}
			if oldStr == newStr {
				return tools.ErrorResult("old_string and new_string are identical")
			}

			data, err := client.ReadFile(ctx, path)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "not found") {
					return tools.ErrorResult(fmt.Sprintf("file does not exist: %s", path))
				}
				return tools.ErrorResult(fmt.Sprintf("failed to read webdav file: %v", err))
			}

			content := string(data)
			count := strings.Count(content, oldStr)
			if count == 0 {
				return tools.ErrorResult("old_string not found in file")
			}
			if !replaceAll && count > 1 {
				return tools.ErrorResult(fmt.Sprintf("old_string found %d times — use replace_all=true or provide a more specific match", count))
			}
			newContent := strings.Replace(content, oldStr, newStr, -1)
			if !replaceAll {
				newContent = strings.Replace(content, oldStr, newStr, 1)
			}
			if err := client.WriteFile(ctx, path, []byte(newContent), false); err != nil {
				return tools.ErrorResult(fmt.Sprintf("failed to write webdav file: %v", err))
			}
			return tools.SilentResult(fmt.Sprintf("WebDAV file edited: %s (%d replacement(s))", path, count))
		},
	}
}

func newWebDAVDeleteFileTool(name string, client *webdavmount.Client) tools.Tool {
	return &webDAVTool{
		name:        name,
		description: "Delete a file from the configured WebDAV root",
		parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "File or directory path relative to the WebDAV root.",
				},
			},
			"required": []string{"path"},
		},
		execute: func(ctx context.Context, args map[string]any) *tools.Result {
			path, _ := args["path"].(string)
			if path == "" {
				return tools.ErrorResult("path is required")
			}
			if err := client.DeleteFile(ctx, path); err != nil {
				if os.IsNotExist(err) {
					return tools.ErrorResult(fmt.Sprintf("file does not exist: %s", path))
				}
				return tools.ErrorResult(fmt.Sprintf("failed to delete webdav file: %v", err))
			}
			return tools.SilentResult(fmt.Sprintf("WebDAV file deleted: %s", path))
		},
	}
}

func newWebDAVMkdirTool(name string, client *webdavmount.Client) tools.Tool {
	return &webDAVTool{
		name:        name,
		description: "Create a directory tree in the configured WebDAV root",
		parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Directory path relative to the WebDAV root.",
				},
			},
			"required": []string{"path"},
		},
		execute: func(ctx context.Context, args map[string]any) *tools.Result {
			path, _ := args["path"].(string)
			if path == "" {
				return tools.ErrorResult("path is required")
			}
			if err := client.EnsureDir(ctx, path); err != nil {
				return tools.ErrorResult(fmt.Sprintf("failed to create webdav directory: %v", err))
			}
			return tools.SilentResult(fmt.Sprintf("WebDAV directory ensured: %s", path))
		},
	}
}

func paginateWebDAVContent(content string, args map[string]any) *tools.Result {
	lines := strings.Split(content, "\n")
	totalLines := len(lines)

	offset := 0
	if v, ok := args["offset"]; ok {
		switch n := v.(type) {
		case float64:
			offset = int(n)
		case int:
			offset = n
		}
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= totalLines {
		return tools.SilentResult(fmt.Sprintf("(offset %d exceeds file length of %d lines)", offset, totalLines))
	}

	limit := 0
	if v, ok := args["limit"]; ok {
		switch n := v.(type) {
		case float64:
			limit = int(n)
		case int:
			limit = n
		}
	}

	sliced := lines[offset:]
	if limit > 0 && limit < len(sliced) {
		sliced = sliced[:limit]
	}
	output := strings.Join(sliced, "\n")
	endLine := offset + len(sliced)
	if len([]rune(output)) <= 50000 {
		if offset > 0 || endLine < totalLines {
			output += fmt.Sprintf("\n\n[Showing lines %d-%d of %d total]", offset, endLine-1, totalLines)
		}
		return tools.SilentResult(output)
	}
	runes := []rune(output)
	if len(runes) > 50000 {
		runes = runes[:50000]
	}
	return tools.SilentResult(string(runes))
}
