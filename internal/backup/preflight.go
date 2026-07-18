package backup

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// PreflightCheck is the result of a single preflight validation item.
type PreflightCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "ok", "missing", "warning"
	Detail string `json:"detail,omitempty"`
	Hint   string `json:"hint,omitempty"`
}

// PreflightResult summarises whether backup can proceed.
type PreflightResult struct {
	Ready  bool             `json:"ready"`
	Checks []PreflightCheck `json:"checks"`

	// Flat fields consumed by the HTTP layer.
	DatabaseEngine     string
	DatabaseToolReady  bool
	DiskSpaceOK        bool
	FreeDiskBytes      int64
	DbSizeBytes        int64
	DataDirSizeBytes   int64
	WorkspaceSizeBytes int64
	Warnings           []string
}

// RunPreflight checks prerequisites before running a backup.
// Checks: SQLite database snapshot availability, free disk space, and estimated DB size.
func RunPreflight(ctx context.Context, dsn, dataDir, workspace string) *PreflightResult {
	// Normalize a nil ctx once so every downstream helper (including
	// exec.CommandContext, which panics on nil) is safe. Historical callers
	// pass nil from tests; defensive at the boundary is cheaper than
	// per-helper guards.
	if ctx == nil {
		ctx = context.Background()
	}

	var checks []PreflightCheck
	ready := true
	mode := DetectDatabaseMode(dsn)
	dbToolReady := mode == DatabaseModeSQLite || dsn == ""

	diskCheck, freeDisk := checkDiskSpace(".")
	checks = append(checks, diskCheck)
	diskOK := diskCheck.Status != "missing"
	if !diskOK {
		ready = false
	}

	var dbSizeBytes int64
	if dsn != "" {
		dbCheck, dbBytes := checkDBSize(ctx, dsn)
		checks = append(checks, dbCheck)
		dbSizeBytes = dbBytes
	}

	// Collect warnings from non-ok checks (use make to avoid JSON null).
	// Both "warning" and "missing" surface Detail (the problem) so the user
	// sees the actual cause, not just the Hint (the fix).
	warnings := make([]string, 0)
	for _, c := range checks {
		if (c.Status == "warning" || c.Status == "missing") && c.Detail != "" {
			warnings = append(warnings, c.Detail)
		}
		if c.Hint != "" {
			warnings = append(warnings, c.Hint)
		}
	}

	return &PreflightResult{
		Ready:              ready,
		Checks:             checks,
		DatabaseEngine:     string(mode),
		DatabaseToolReady:  dbToolReady,
		DiskSpaceOK:        diskOK,
		FreeDiskBytes:      freeDisk,
		DbSizeBytes:        dbSizeBytes,
		DataDirSizeBytes:   DirSize(dataDir),
		WorkspaceSizeBytes: DirSize(workspace),
		Warnings:           warnings,
	}
}

// DirSize returns the total size of all regular files under path.
// Returns 0 on any error (missing dir, permission, etc.).
func DirSize(path string) int64 {
	if path == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip errors, best-effort
		}
		if !d.IsDir() {
			if info, e := d.Info(); e == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

// FormatBytes returns a human-readable byte size (e.g. "1.5 GB", "340 MB").
func FormatBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/float64(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func checkDBSize(_ context.Context, dsn string) (PreflightCheck, int64) {
	dbPath := SQLitePathFromDSN(dsn)
	if dbPath == "" {
		return PreflightCheck{
			Name:   "db_size",
			Status: "warning",
			Detail: "could not resolve SQLite database path",
		}, 0
	}

	info, err := os.Stat(dbPath)
	if err != nil {
		return PreflightCheck{
			Name:   "db_size",
			Status: "warning",
			Detail: fmt.Sprintf("could not stat SQLite db: %v", err),
		}, 0
	}

	return PreflightCheck{
		Name:   "db_size",
		Status: "ok",
		Detail: fmt.Sprintf("SQLite db %d MB", info.Size()>>20),
	}, info.Size()
}
