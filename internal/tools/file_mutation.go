package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	mutationStatusPreviewReady         = "preview_ready"
	mutationStatusConfirmationRequired = "confirmation_required"
	mutationStatusApplied              = "applied"
	mutationStatusRolledBack           = "rolled_back"

	mutationTargetHostFS = "hostfs"
	mutationTargetWebDAV = "webdav"

	mutationOpWrite  = "write"
	mutationOpAppend = "append"
	mutationOpEdit   = "edit"
	mutationOpDelete = "delete"
)

type mutationRecord struct {
	ID                 string    `json:"id"`
	Tool               string    `json:"tool"`
	Operation          string    `json:"operation"`
	Status             string    `json:"status"`
	TargetKind         string    `json:"target_kind"`
	RequestedPath      string    `json:"requested_path"`
	ResolvedPath       string    `json:"resolved_path"`
	BeforeExists       bool      `json:"before_exists"`
	AfterExists        bool      `json:"after_exists"`
	BeforeHash         string    `json:"before_hash"`
	AfterHash          string    `json:"after_hash"`
	BeforeSnapshotPath string    `json:"before_snapshot_path,omitempty"`
	AfterSnapshotPath  string    `json:"after_snapshot_path,omitempty"`
	BytesBefore        int       `json:"bytes_before"`
	BytesAfter         int       `json:"bytes_after"`
	ReplaceCount       int       `json:"replace_count,omitempty"`
	AppendMode         bool      `json:"append_mode,omitempty"`
	Deliver            bool      `json:"deliver,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type mutationTarget struct {
	kind          string
	requestedPath string
	resolvedPath  string
	read          func(context.Context) (string, bool, error)
	write         func(context.Context, string) error
	delete        func(context.Context) error
	afterApply    func(context.Context, string, string)
	validate      func(context.Context, string) (string, error)
}

type mutationJournal struct {
	dir string
	mu  sync.Mutex
}

var defaultMutationJournal = newMutationJournal(filepath.Join(os.TempDir(), "goclaw-change-journal"))

func newMutationJournal(dir string) *mutationJournal {
	return &mutationJournal{dir: dir}
}

func (j *mutationJournal) create(record *mutationRecord, beforeContent, afterContent string) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	if record.ID == "" {
		record.ID = uuid.Must(uuid.NewV7()).String()
	}
	now := time.Now().UTC()
	if record.CreatedAt.IsZero() {
		record.CreatedAt = now
	}
	record.UpdatedAt = now
	record.BeforeHash = hashMutationContent(beforeContent)
	record.AfterHash = hashMutationContent(afterContent)
	record.BytesBefore = len(beforeContent)
	record.BytesAfter = len(afterContent)

	if err := os.MkdirAll(j.dir, 0o755); err != nil {
		return err
	}
	if record.BeforeExists {
		record.BeforeSnapshotPath = filepath.Join(j.dir, record.ID+"-before.txt")
		if err := os.WriteFile(record.BeforeSnapshotPath, []byte(beforeContent), 0o600); err != nil {
			return err
		}
	}
	if record.AfterExists {
		record.AfterSnapshotPath = filepath.Join(j.dir, record.ID+"-after.txt")
		if err := os.WriteFile(record.AfterSnapshotPath, []byte(afterContent), 0o600); err != nil {
			return err
		}
	}
	return j.saveLocked(record)
}

func (j *mutationJournal) save(record *mutationRecord) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	record.UpdatedAt = time.Now().UTC()
	return j.saveLocked(record)
}

func (j *mutationJournal) saveLocked(record *mutationRecord) error {
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(j.dir, record.ID+".json"), raw, 0o600)
}

func (j *mutationJournal) load(changeID string) (*mutationRecord, error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	raw, err := os.ReadFile(filepath.Join(j.dir, changeID+".json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("change %s not found", changeID)
		}
		return nil, err
	}
	var record mutationRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	return &record, nil
}

func (j *mutationJournal) readBefore(record *mutationRecord) (string, error) {
	if !record.BeforeExists || record.BeforeSnapshotPath == "" {
		return "", nil
	}
	data, err := os.ReadFile(record.BeforeSnapshotPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (j *mutationJournal) readAfter(record *mutationRecord) (string, error) {
	if !record.AfterExists || record.AfterSnapshotPath == "" {
		return "", nil
	}
	data, err := os.ReadFile(record.AfterSnapshotPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func mutationResult(status string, record *mutationRecord, beforeContent, afterContent string, extra map[string]any) *Result {
	payload := map[string]any{
		"status":         status,
		"change_id":      record.ID,
		"tool":           record.Tool,
		"operation":      record.Operation,
		"target_kind":    record.TargetKind,
		"path":           record.RequestedPath,
		"resolved_path":  record.ResolvedPath,
		"bytes_before":   record.BytesBefore,
		"bytes_after":    record.BytesAfter,
		"rollback_ready": record.Status == mutationStatusApplied,
	}
	if record.ReplaceCount > 0 {
		payload["replace_count"] = record.ReplaceCount
	}
	if beforeContent != "" || record.BeforeExists {
		payload["before_preview"] = previewLargeText(beforeContent, 240, 120)
	}
	if afterContent != "" || record.AfterExists {
		payload["after_preview"] = previewLargeText(afterContent, 240, 120)
	}
	for k, v := range extra {
		payload[k] = v
	}
	raw, _ := json.Marshal(payload)
	return SilentResult(string(raw))
}

func mutationUnsupportedResult(toolName, path string) *Result {
	return StructuredErrorResult(
		"unsupported_target",
		fmt.Sprintf("%s preview/confirm is only supported for workspace and WebDAV files", toolName),
		map[string]any{
			"tool": toolName,
			"path": path,
		},
	)
}

func mutationConflictResult(changeID, path, reason string) *Result {
	return StructuredErrorResult(
		"change_conflict",
		reason,
		map[string]any{
			"change_id": changeID,
			"path":      path,
		},
	)
}

func hashMutationContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
