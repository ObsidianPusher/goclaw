package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/webdavmount"
)

// WriteFileTool writes content to a file, optionally through a sandbox container.
type WriteFileTool struct {
	workspace       string
	restrict        bool
	allowedPrefixes []string                // extra allowed path prefixes (cross-drive on Windows)
	deniedPrefixes  []string                // path prefixes to deny access to (e.g. .goclaw)
	contextFileIntc *ContextFileInterceptor // nil = no virtual FS routing
	memIntc         *MemoryInterceptor      // nil = no memory routing
	webdavResolver  func(context.Context) []webdavmount.MountInfo
	permStore       store.ConfigPermissionStore // nil = no group write restriction
	workspaceIntc   *WorkspaceInterceptor       // nil = no team workspace validation
	vaultIntc       *VaultInterceptor           // nil = no vault registration
}

// AllowPaths adds extra path prefixes that write_file is allowed to access
// even when restrict_to_workspace is true (e.g. cross-drive on Windows).
func (t *WriteFileTool) AllowPaths(prefixes ...string) {
	t.allowedPrefixes = append(t.allowedPrefixes, prefixes...)
}

// DenyPaths adds path prefixes that write_file must reject.
func (t *WriteFileTool) DenyPaths(prefixes ...string) {
	t.deniedPrefixes = append(t.deniedPrefixes, prefixes...)
}

// SetContextFileInterceptor enables virtual FS routing for context files.
func (t *WriteFileTool) SetContextFileInterceptor(intc *ContextFileInterceptor) {
	t.contextFileIntc = intc
}

// SetMemoryInterceptor enables virtual FS routing for memory files.
func (t *WriteFileTool) SetMemoryInterceptor(intc *MemoryInterceptor) {
	t.memIntc = intc
}

// SetWebDAVResolver enables mounted WebDAV resolution for /mnt/<mount>/... paths.
func (t *WriteFileTool) SetWebDAVResolver(fn func(context.Context) []webdavmount.MountInfo) {
	t.webdavResolver = fn
}

// SetConfigPermStore enables group write permission checks.
func (t *WriteFileTool) SetConfigPermStore(s store.ConfigPermissionStore) {
	t.permStore = s
}

// SetWorkspaceInterceptor enables team workspace validation and event broadcasting.
func (t *WriteFileTool) SetWorkspaceInterceptor(intc *WorkspaceInterceptor) {
	t.workspaceIntc = intc
}

// SetVaultInterceptor enables vault document registration on file writes.
func (t *WriteFileTool) SetVaultInterceptor(v *VaultInterceptor) {
	t.vaultIntc = v
}

func NewWriteFileTool(workspace string, restrict bool) *WriteFileTool {
	return &WriteFileTool{workspace: workspace, restrict: restrict}
}

// SetSandboxKey is a no-op; sandbox key is now read from ctx (thread-safe).
func (t *WriteFileTool) SetSandboxKey(key string) {}

func (t *WriteFileTool) Name() string { return "write_file" }
func (t *WriteFileTool) Description() string {
	return "Write content to a file, creating directories as needed. " +
		"Relative paths resolve from the working directory; absolute paths must stay inside the agent's file access root. " +
		"IMPORTANT: content longer than ~12000 characters may be truncated by the API. " +
		"For large files, use the edit tool to build the file in sections, or split into multiple write_file calls with append=true."
}
func (t *WriteFileTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "File path. Relative paths resolve from the working directory; absolute paths must stay inside the agent's file access root.",
			},
			"content": map[string]any{
				"type":        "string",
				"description": "Content to write",
			},
			"append": map[string]any{
				"type":        "boolean",
				"description": "Append content to the file instead of overwriting. Use this to build large files in chunks.",
			},
			"deliver": map[string]any{
				"type":        "boolean",
				"description": "Deliver this file to the user as an attachment. Defaults to true. Set to false ONLY for intermediate/temporary files the user will never see (e.g. config, cache, temp scripts). For any file the user requested or should receive, keep true (default).",
			},
			"preview": map[string]any{
				"type":        "boolean",
				"description": "Preview the exact file mutation without applying it. Returns a change_id that can be confirmed later.",
			},
			"require_confirm": map[string]any{
				"type":        "boolean",
				"description": "Prepare the mutation and require a follow-up call with confirm_change_id before applying it.",
			},
			"confirm_change_id": map[string]any{
				"type":        "string",
				"description": "Apply a previously previewed or confirmation-required mutation by change_id.",
			},
		},
	}
}

func (t *WriteFileTool) Execute(ctx context.Context, args map[string]any) *Result {
	path, _ := args["path"].(string)
	content, _ := args["content"].(string)
	appendMode, _ := args["append"].(bool)
	preview, _ := args["preview"].(bool)
	requireConfirm, _ := args["require_confirm"].(bool)
	confirmChangeID, _ := args["confirm_change_id"].(string)
	deliver := true
	if v, ok := args["deliver"].(bool); ok {
		deliver = v
	}

	if confirmChangeID != "" {
		return t.confirmChange(ctx, confirmChangeID)
	}
	if path == "" {
		return ErrorResult("path is required")
	}

	// Group write permission check
	if t.permStore != nil {
		if err := store.CheckFileWriterPermission(ctx, t.permStore); err != nil {
			return ErrorResult(err.Error())
		}
	}

	if preview || requireConfirm {
		if _, ok := isContextFile(path, t.workspace); ok || (t.memIntc != nil && isMemoryPath(path, effectiveWorkspace(ctx, t.workspace))) {
			return mutationUnsupportedResult(t.Name(), path)
		}
	}

	// Virtual FS: route context files to DB
	if !preview && !requireConfirm && t.contextFileIntc != nil {
		if handled, err := t.contextFileIntc.WriteFile(ctx, path, content); handled {
			if err != nil {
				return ErrorResult(fmt.Sprintf("failed to write context file: %v", err))
			}
			return SilentResult(fmt.Sprintf("Context file written: %s (%d bytes)", path, len(content)))
		}
	}

	// Virtual FS: route memory files to DB
	if !preview && !requireConfirm && t.memIntc != nil {
		if mwr, err := t.memIntc.WriteFile(ctx, path, content, appendMode); mwr.Handled {
			if err != nil {
				return ErrorResult(fmt.Sprintf("failed to write memory file: %v", err))
			}
			msg := fmt.Sprintf("Memory file written: %s (%d bytes)", path, len(content))
			if mwr.KGTriggered {
				msg += "\n\n[Knowledge graph extraction triggered in background. The knowledge system may take a moment to fully update with new entities and relationships.]"
			}
			if mwr.PreviousContent != "" {
				prev := mwr.PreviousContent
				prevRunes := []rune(prev)
				if len(prevRunes) > 4000 {
					prev = string(prevRunes[:4000]) + "\n... (truncated)"
				}
				msg += fmt.Sprintf("\n\n⚠️ WARNING: This file had existing content (%d chars) that was replaced. "+
					"If the old content below contains information not present in your new version, "+
					"please re-write the file to merge both.\n\n"+
					"--- PREVIOUS CONTENT ---\n%s\n--- END PREVIOUS CONTENT ---",
					len([]rune(mwr.PreviousContent)), prev)
			}
			return SilentResult(msg)
		}
	}

	target, err := t.resolveMutationTarget(ctx, path)
	if err != nil {
		return ErrorResult(err.Error())
	}
	beforeContent, beforeExists, err := target.read(ctx)
	if err != nil {
		return ErrorResult(err.Error())
	}
	afterContent := content
	op := mutationOpWrite
	if appendMode {
		op = mutationOpAppend
		if beforeExists {
			afterContent = beforeContent + content
		}
	}
	if target.validate != nil {
		validatedOp, err := target.validate(ctx, afterContent)
		if err != nil {
			return ErrorResult(err.Error())
		}
		if validatedOp == mutationOpDelete {
			op = validatedOp
		}
	}
	record := &mutationRecord{
		Tool:          t.Name(),
		Operation:     op,
		Status:        mutationStatusApplied,
		TargetKind:    target.kind,
		RequestedPath: path,
		ResolvedPath:  target.resolvedPath,
		BeforeExists:  beforeExists,
		AfterExists:   op != mutationOpDelete,
		AppendMode:    appendMode,
		Deliver:       deliver,
	}
	if preview || requireConfirm {
		if requireConfirm {
			record.Status = mutationStatusConfirmationRequired
		} else {
			record.Status = mutationStatusPreviewReady
		}
		if err := defaultMutationJournal.create(record, beforeContent, afterContent); err != nil {
			return ErrorResult(fmt.Sprintf("failed to prepare change preview: %v", err))
		}
		return mutationResult(record.Status, record, beforeContent, afterContent, map[string]any{
			"deliver":     deliver,
			"append_mode": appendMode,
		})
	}
	if err := defaultMutationJournal.create(record, beforeContent, afterContent); err != nil {
		return ErrorResult(fmt.Sprintf("failed to record change: %v", err))
	}
	return t.applyChange(ctx, target, record, beforeContent, afterContent)
}

func (t *WriteFileTool) resolveWebDAVMount(ctx context.Context, resolved string) (string, bool, *webdavmount.Client) {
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

func (t *WriteFileTool) resolveMutationTarget(ctx context.Context, path string) (*mutationTarget, error) {
	workspace := ToolWorkspaceFromCtx(ctx)
	if workspace == "" {
		workspace = t.workspace
	}
	allowed := allowedWriteWithTeamWorkspace(ctx, t.allowedPrefixes)
	resolved, err := resolvePathWithAllowed(path, workspace, effectiveRestrict(ctx, t.restrict), allowed)
	if err != nil {
		return nil, err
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
			requestedPath: path,
			resolvedPath:  resolved,
			read: func(ctx context.Context) (string, bool, error) {
				data, err := client.ReadFile(ctx, remotePath)
				if err != nil {
					return "", false, nil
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
		requestedPath: path,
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
		validate: func(ctx context.Context, content string) (string, error) {
			if t.workspaceIntc == nil {
				return mutationOpWrite, nil
			}
			isDelete, err := t.workspaceIntc.HandleWrite(ctx, resolved, content)
			if err != nil {
				return "", err
			}
			if isDelete {
				return mutationOpDelete, nil
			}
			return mutationOpWrite, nil
		},
	}, nil
}

func (t *WriteFileTool) confirmChange(ctx context.Context, changeID string) *Result {
	record, err := defaultMutationJournal.load(changeID)
	if err != nil {
		return StructuredErrorResult("change_not_found", err.Error(), map[string]any{"change_id": changeID})
	}
	if record.Tool != t.Name() {
		return StructuredErrorResult("change_tool_mismatch", "change was created by a different tool", map[string]any{
			"change_id": changeID,
			"tool":      record.Tool,
		})
	}
	if record.Status != mutationStatusPreviewReady && record.Status != mutationStatusConfirmationRequired {
		return StructuredErrorResult("change_not_pending", "change is not pending confirmation", map[string]any{
			"change_id": changeID,
			"status":    record.Status,
		})
	}
	target, err := t.resolveMutationTarget(ctx, record.RequestedPath)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if target.resolvedPath != record.ResolvedPath || target.kind != record.TargetKind {
		return mutationConflictResult(changeID, record.RequestedPath, "change target no longer resolves to the same location")
	}
	beforeContent, err := defaultMutationJournal.readBefore(record)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to load change snapshot: %v", err))
	}
	afterContent, err := defaultMutationJournal.readAfter(record)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to load change snapshot: %v", err))
	}
	record.Status = mutationStatusApplied
	return t.applyChange(ctx, target, record, beforeContent, afterContent)
}

func (t *WriteFileTool) applyChange(ctx context.Context, target *mutationTarget, record *mutationRecord, beforeContent, afterContent string) *Result {
	currentContent, currentExists, err := target.read(ctx)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if currentExists != record.BeforeExists {
		return mutationConflictResult(record.ID, record.RequestedPath, "file changed since preview was prepared")
	}
	if currentExists && hashMutationContent(currentContent) != record.BeforeHash {
		return mutationConflictResult(record.ID, record.RequestedPath, "file content changed since preview was prepared")
	}

	action := "write"
	switch record.Operation {
	case mutationOpDelete:
		action = "delete"
		if err := target.delete(ctx); err != nil {
			return ErrorResult(err.Error())
		}
	default:
		if err := target.write(ctx, afterContent); err != nil {
			return ErrorResult(err.Error())
		}
	}
	if target.afterApply != nil {
		target.afterApply(ctx, action, afterContent)
	}
	record.Status = mutationStatusApplied
	if err := defaultMutationJournal.save(record); err != nil {
		return ErrorResult(fmt.Sprintf("change applied but journal update failed: %v", err))
	}

	result := mutationResult(mutationStatusApplied, record, beforeContent, afterContent, map[string]any{
		"deliver": record.Deliver,
	})
	if record.Operation != mutationOpDelete {
		result.Deliverable = afterContent
	}
	if !record.Deliver || record.Operation == mutationOpDelete {
		return result
	}

	if target.kind == mutationTargetWebDAV {
		tmp, err := os.CreateTemp("", "goclaw-webdav-*-"+filepath.Base(record.RequestedPath))
		if err == nil {
			_, _ = tmp.WriteString(afterContent)
			_ = tmp.Close()
			result.Media = []bus.MediaFile{{Path: tmp.Name(), Filename: filepath.Base(record.RequestedPath)}}
		}
		return result
	}

	result.Media = []bus.MediaFile{{Path: target.resolvedPath, Filename: filepath.Base(target.resolvedPath)}}
	if dm := DeliveredMediaFromCtx(ctx); dm != nil {
		dm.Mark(target.resolvedPath)
	}
	return result
}
