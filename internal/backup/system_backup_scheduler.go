package backup

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/config"
)

// SystemBackupRunner executes scheduled system backups.
type SystemBackupRunner interface {
	Run(ctx context.Context, opts Options) (*BackupManifest, error)
}

// SystemBackupScheduler triggers periodic backups when enabled.
type SystemBackupScheduler struct {
	cfg       *config.Config
	dsn       string
	version   string
	runner    SystemBackupRunner
	mu        sync.Mutex
	stopCh    chan struct{}
	running   bool
	lastRunAt time.Time
}

// NewSystemBackupScheduler creates a scheduler for system backups.
func NewSystemBackupScheduler(cfg *config.Config, dsn, version string, runner SystemBackupRunner) *SystemBackupScheduler {
	if runner == nil {
		runner = systemBackupRunnerFunc(Run)
	}
	return &SystemBackupScheduler{cfg: cfg, dsn: dsn, version: version, runner: runner}
}

// Start begins the scheduling loop if interval is configured.
func (s *SystemBackupScheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	s.stopCh = stopCh
	s.running = true
	interval := s.interval()
	s.mu.Unlock()

	if interval <= 0 {
		slog.Info("system backup scheduler disabled", "output_dir", s.outputDir())
	} else {
		slog.Info("system backup scheduler started", "interval_minutes", s.cfg.Backup.IntervalMinutes, "output_dir", s.outputDir())
	}

	go s.loop(ctx, stopCh)
}

// Stop stops the scheduling loop.
func (s *SystemBackupScheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	close(s.stopCh)
	s.running = false
}

func (s *SystemBackupScheduler) loop(ctx context.Context, stopCh <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	s.mu.Lock()
	if s.lastRunAt.IsZero() {
		s.lastRunAt = time.Now()
	}
	s.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return
		case <-stopCh:
			return
		case <-ticker.C:
			s.maybeRun(ctx, "scheduled")
		}
	}
}

func (s *SystemBackupScheduler) maybeRun(ctx context.Context, trigger string) {
	if s.cfg == nil || s.interval() <= 0 {
		return
	}
	interval := s.interval()
	s.mu.Lock()
	lastRunAt := s.lastRunAt
	s.mu.Unlock()
	if !lastRunAt.IsZero() && time.Since(lastRunAt) < interval {
		return
	}
	if !TryStartOperation() {
		return
	}
	defer EndOperation()

	outputDir := s.outputDir()
	if outputDir == "" {
		return
	}
	if err := EnsureSystemBackupDir(outputDir); err != nil {
		slog.Warn("system backup scheduler: create output dir failed", "error", err, "dir", outputDir)
		return
	}

	ts := time.Now().UTC().Format("20060102-150405")
	finalName := SystemBackupFileName(ts)
	tmpPath := filepath.Join(outputDir, "."+finalName+".tmp")
	finalPath := filepath.Join(outputDir, finalName)

	opts := Options{
		DSN:           s.dsn,
		DataDir:       s.cfg.ResolvedDataDir(),
		WorkspacePath: s.cfg.WorkspacePath(),
		OutputPath:    tmpPath,
		CreatedBy:     "scheduler",
		GoclawVersion: s.version,
		ProgressFn: func(phase, detail string) {
			slog.Info("system backup scheduler progress", "trigger", trigger, "phase", phase, "detail", detail)
		},
	}

	if _, err := s.runner.Run(ctx, opts); err != nil {
		slog.Error("system backup scheduler failed", "trigger", trigger, "error", err)
		_ = os.Remove(tmpPath)
		return
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		slog.Error("system backup scheduler finalize failed", "trigger", trigger, "error", err)
		_ = os.Remove(tmpPath)
		return
	}
	s.mu.Lock()
	s.lastRunAt = time.Now()
	s.mu.Unlock()
	slog.Info("system backup scheduler completed", "trigger", trigger, "path", finalPath)
}

func (s *SystemBackupScheduler) interval() time.Duration {
	if s.cfg == nil || s.cfg.Backup.IntervalMinutes <= 0 {
		return 0
	}
	return time.Duration(s.cfg.Backup.IntervalMinutes) * time.Minute
}

func (s *SystemBackupScheduler) outputDir() string {
	if s.cfg == nil {
		return ""
	}
	return ResolveSystemBackupDir(s.cfg.Backup.OutputDir)
}

type systemBackupRunnerFunc func(context.Context, Options) (*BackupManifest, error)

func (f systemBackupRunnerFunc) Run(ctx context.Context, opts Options) (*BackupManifest, error) {
	return f(ctx, opts)
}
