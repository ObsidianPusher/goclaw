package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/webdavmount"
)

// ListFilesTool lists files in a directory.
type ListFilesTool struct {
	workspace       string
	restrict        bool
	allowedPrefixes []string                // extra allowed path prefixes (e.g. skills dirs)
	deniedPrefixes  []string                // path prefixes to deny access to (e.g. .goclaw)
	contextFileIntc *ContextFileInterceptor // unused, satisfies InterceptorAware
	memIntc         *MemoryInterceptor      // nil = no memory routing
	webdavResolver  func(context.Context) []webdavmount.MountInfo
}

func (t *ListFilesTool) SetContextFileInterceptor(intc *ContextFileInterceptor) {
	t.contextFileIntc = intc
}

func (t *ListFilesTool) SetMemoryInterceptor(intc *MemoryInterceptor) {
	t.memIntc = intc
}

// SetWebDAVResolver enables mounted WebDAV resolution for /mnt/<mount>/... paths.
func (t *ListFilesTool) SetWebDAVResolver(fn func(context.Context) []webdavmount.MountInfo) {
	t.webdavResolver = fn
}

// AllowPaths adds extra path prefixes that list_files is allowed to access
// even when restrict_to_workspace is true (e.g. skills directories).
func (t *ListFilesTool) AllowPaths(prefixes ...string) {
	t.allowedPrefixes = append(t.allowedPrefixes, prefixes...)
}

// DenyPaths adds path prefixes that list_files must reject/filter.
func (t *ListFilesTool) DenyPaths(prefixes ...string) {
	t.deniedPrefixes = append(t.deniedPrefixes, prefixes...)
}

func NewListFilesTool(workspace string, restrict bool) *ListFilesTool {
	return &ListFilesTool{workspace: workspace, restrict: restrict}
}

// SetSandboxKey is a no-op; sandbox key is now read from ctx (thread-safe).
func (t *ListFilesTool) SetSandboxKey(key string) {}

func (t *ListFilesTool) Name() string        { return "list_files" }
func (t *ListFilesTool) Description() string { return "List files and directories in a path" }
func (t *ListFilesTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Directory path. Relative paths resolve from the working directory; absolute paths must stay inside the agent's file access root. Omit for the working directory root.",
			},
		},
	}
}

func (t *ListFilesTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	if path == "" {
		path = "."
	}

	// Virtual FS: route memory directory listing to DB
	if t.memIntc != nil {
		if listing, handled, err := t.memIntc.ListFiles(ctx, path); handled {
			if err != nil {
				return ErrorResult(fmt.Sprintf("failed to list memory files: %v", err))
			}
			if listing == "" {
				return SilentResult("No memory files stored yet")
			}
			return SilentResult(listing + "\n[Source: database, not filesystem]")
		}
	}

	// Host execution — use per-user workspace from context if available
	workspace := ToolWorkspaceFromCtx(ctx)
	if workspace == "" {
		workspace = t.workspace
	}
	allowed := allowedWithTeamWorkspace(ctx, t.allowedPrefixes)
	resolved, err := resolvePathWithAllowed(path, workspace, effectiveRestrict(ctx, t.restrict), allowed)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if err := checkDeniedPath(resolved, t.workspace, t.deniedPrefixes); err != nil {
		return ErrorResult(err.Error())
	}
	if err := rejectDreamingPath(resolved); err != nil {
		return ErrorResult(err.Error())
	}

	if entries, ok, err := t.listWebDAVMount(ctx, resolved); ok {
		if err != nil {
			return ErrorResult(fmt.Sprintf("failed to list webdav directory: %v", err))
		}
		var sb strings.Builder
		for _, entry := range entries {
			if entry.IsDir {
				fmt.Fprintf(&sb, "[DIR]  %s/\n", entry.Name)
			} else {
				fmt.Fprintf(&sb, "[FILE] %s (%d bytes)\n", entry.Name, entry.Size)
			}
		}
		return SilentResult(sb.String())
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			msg := fmt.Sprintf("Directory does not exist: %s", path)
			if teamWs := ToolTeamWorkspaceFromCtx(ctx); teamWs != "" && !strings.HasPrefix(resolved, teamWs) {
				msg += fmt.Sprintf("\nHint: try the team workspace path: list_files(path=\"%s/%s\")", teamWs, path)
			}
			return SilentResult(msg)
		}
		return ErrorResult(fmt.Sprintf("failed to list directory: %v", err))
	}

	var sb strings.Builder
	for _, entry := range entries {
		// Filter out denied entries (both files and directories) from listing.
		if len(t.deniedPrefixes) > 0 {
			entryPath := filepath.Join(resolved, entry.Name())
			if checkDeniedPath(entryPath, t.workspace, t.deniedPrefixes) != nil {
				continue
			}
		}

		info, _ := entry.Info()
		if entry.IsDir() {
			fmt.Fprintf(&sb, "[DIR]  %s/\n", entry.Name())
		} else if info != nil {
			fmt.Fprintf(&sb, "[FILE] %s (%d bytes)\n", entry.Name(), info.Size())
		} else {
			fmt.Fprintf(&sb, "[FILE] %s\n", entry.Name())
		}
	}

	return SilentResult(sb.String())
}

func (t *ListFilesTool) listWebDAVMount(ctx context.Context, resolved string) ([]webdavmount.Entry, bool, error) {
	if t.webdavResolver == nil {
		return nil, false, nil
	}
	for _, mount := range t.webdavResolver(ctx) {
		if rel, ok := webdavmount.RelPath(resolved, mount.MountName); ok {
			client, err := webdavmount.NewClient(webdavmount.Config{
				IP:        mount.IP,
				Port:      mount.Port,
				DAVSuffix: mount.DAVSuffix,
				Username:  mount.Username,
				Password:  mount.Password,
				MountName: mount.MountName,
			})
			if err != nil {
				return nil, true, err
			}
			entries, err := client.ListFiles(ctx, rel)
			return entries, true, err
		}
	}
	return nil, false, nil
}
