package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/webdavmount"
)

type RollbackChangeTool struct {
	workspace       string
	restrict        bool
	allowedPrefixes []string
	deniedPrefixes  []string
	webdavResolver  func(context.Context) []webdavmount.MountInfo
	workspaceIntc   *WorkspaceInterceptor
	vaultIntc       *VaultInterceptor
	permStore       store.ConfigPermissionStore
}

func NewRollbackChangeTool(workspace string, restrict bool) *RollbackChangeTool {
	return &RollbackChangeTool{workspace: workspace, restrict: restrict}
}

func (t *RollbackChangeTool) Name() string { return "rollback_change" }

func (t *RollbackChangeTool) Description() string {
	return "Rollback a previously applied write_file or edit change by change_id."
}

func (t *RollbackChangeTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"change_id": map[string]any{
				"type":        "string",
				"description": "The change_id returned by write_file or edit preview/apply results.",
			},
		},
		"required": []string{"change_id"},
	}
}

func (t *RollbackChangeTool) SetSandboxKey(string) {}

func (t *RollbackChangeTool) AllowPaths(prefixes ...string) {
	t.allowedPrefixes = append(t.allowedPrefixes, prefixes...)
}

func (t *RollbackChangeTool) DenyPaths(prefixes ...string) {
	t.deniedPrefixes = append(t.deniedPrefixes, prefixes...)
}

func (t *RollbackChangeTool) SetWebDAVResolver(fn func(context.Context) []webdavmount.MountInfo) {
	t.webdavResolver = fn
}

func (t *RollbackChangeTool) SetWorkspaceInterceptor(intc *WorkspaceInterceptor) {
	t.workspaceIntc = intc
}

func (t *RollbackChangeTool) SetVaultInterceptor(v *VaultInterceptor) {
	t.vaultIntc = v
}

func (t *RollbackChangeTool) SetConfigPermStore(s store.ConfigPermissionStore) {
	t.permStore = s
}

func (t *RollbackChangeTool) Execute(ctx context.Context, args map[string]any) *Result {
	changeID, _ := args["change_id"].(string)
	if changeID == "" {
		return ErrorResult("change_id is required")
	}
	if t.permStore != nil {
		if err := store.CheckFileWriterPermission(ctx, t.permStore); err != nil {
			return ErrorResult(err.Error())
		}
	}

	record, err := defaultMutationJournal.load(changeID)
	if err != nil {
		return StructuredErrorResult("change_not_found", err.Error(), map[string]any{"change_id": changeID})
	}
	if record.Status != mutationStatusApplied {
		return StructuredErrorResult("change_not_applied", "only applied changes can be rolled back", map[string]any{
			"change_id": changeID,
			"status":    record.Status,
		})
	}
	if record.Tool != "write_file" && record.Tool != "edit" {
		return StructuredErrorResult("change_not_supported", "only write_file and edit changes can be rolled back", map[string]any{
			"change_id": changeID,
			"tool":      record.Tool,
		})
	}

	target, err := t.resolveMutationTarget(ctx, record)
	if err != nil {
		return ErrorResult(err.Error())
	}
	currentContent, currentExists, err := target.read(ctx)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if currentExists != record.AfterExists {
		return mutationConflictResult(changeID, record.RequestedPath, "file changed after the recorded mutation was applied")
	}
	if currentExists && hashMutationContent(currentContent) != record.AfterHash {
		return mutationConflictResult(changeID, record.RequestedPath, "file content changed after the recorded mutation was applied")
	}

	beforeContent, err := defaultMutationJournal.readBefore(record)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to load rollback snapshot: %v", err))
	}
	action := "write"
	if record.BeforeExists {
		if err := target.write(ctx, beforeContent); err != nil {
			return ErrorResult(err.Error())
		}
	} else {
		action = "delete"
		if err := target.delete(ctx); err != nil {
			return ErrorResult(err.Error())
		}
	}
	if target.afterApply != nil {
		target.afterApply(ctx, action, beforeContent)
	}
	record.Status = mutationStatusRolledBack
	if err := defaultMutationJournal.save(record); err != nil {
		return ErrorResult(fmt.Sprintf("change rolled back but journal update failed: %v", err))
	}
	return mutationResult(mutationStatusRolledBack, record, currentContent, beforeContent, nil)
}

func (t *RollbackChangeTool) resolveMutationTarget(ctx context.Context, record *mutationRecord) (*mutationTarget, error) {
	workspace := ToolWorkspaceFromCtx(ctx)
	if workspace == "" {
		workspace = t.workspace
	}
	allowed := allowedWriteWithTeamWorkspace(ctx, t.allowedPrefixes)
	resolved, err := resolvePathWithAllowed(record.RequestedPath, workspace, effectiveRestrict(ctx, t.restrict), allowed)
	if err != nil {
		return nil, err
	}
	if resolved != record.ResolvedPath {
		return nil, fmt.Errorf("change target no longer resolves to the same file")
	}
	if err := checkDeniedPath(resolved, t.workspace, t.deniedPrefixes); err != nil {
		return nil, err
	}
	if err := rejectDreamingPath(resolved); err != nil {
		return nil, err
	}

	if remotePath, ok, client := t.resolveWebDAVMount(ctx, resolved); ok {
		if client == nil {
			return nil, fmt.Errorf("failed to resolve webdav client")
		}
		return &mutationTarget{
			kind:          mutationTargetWebDAV,
			requestedPath: record.RequestedPath,
			resolvedPath:  resolved,
			read: func(ctx context.Context) (string, bool, error) {
				data, err := client.ReadFile(ctx, remotePath)
				if err != nil {
					if os.IsNotExist(err) {
						return "", false, nil
					}
					return "", false, fmt.Errorf("failed to read webdav file: %v", err)
				}
				return string(data), true, nil
			},
			write: func(ctx context.Context, content string) error {
				return client.WriteFile(ctx, remotePath, []byte(content), false)
			},
			delete: func(ctx context.Context) error {
				return client.DeleteFile(ctx, remotePath)
			},
		}, nil
	}

	return &mutationTarget{
		kind:          mutationTargetHostFS,
		requestedPath: record.RequestedPath,
		resolvedPath:  resolved,
		read: func(context.Context) (string, bool, error) {
			data, err := os.ReadFile(resolved)
			if err != nil {
				if os.IsNotExist(err) {
					return "", false, nil
				}
				return "", false, fmt.Errorf("failed to read file: %v", err)
			}
			return string(data), true, nil
		},
		write: func(ctx context.Context, content string) error {
			if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
				return fmt.Errorf("failed to create directory: %v", err)
			}
			if err := os.WriteFile(resolved, []byte(content), 0o644); err != nil {
				return fmt.Errorf("failed to write file: %v", err)
			}
			return nil
		},
		delete: func(ctx context.Context) error {
			if err := os.Remove(resolved); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("failed to delete file: %v", err)
			}
			return nil
		},
		afterApply: func(ctx context.Context, action string, content string) {
			if t.workspaceIntc != nil {
				t.workspaceIntc.AfterWrite(ctx, resolved, action)
			}
			if action == "write" && t.vaultIntc != nil {
				go t.vaultIntc.AfterWrite(context.WithoutCancel(ctx), resolved, content)
			}
		},
	}, nil
}

func (t *RollbackChangeTool) resolveWebDAVMount(ctx context.Context, resolved string) (string, bool, *webdavmount.Client) {
	if t.webdavResolver == nil {
		return "", false, nil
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
				return "", true, nil
			}
			return rel, true, client
		}
	}
	return "", false, nil
}
