package methods

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// TestConfigApply_AtomicUpdate verifies that config updates are atomic.
// If file write fails, database should not be modified.
func TestConfigApply_AtomicUpdate_FileWriteFailure(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")

	// Create initial config
	initialCfg := config.Default()
	initialCfg.LLM.DefaultProvider = "openai"
	if err := config.Save(cfgPath, initialCfg); err != nil {
		t.Fatalf("failed to create initial config: %v", err)
	}

	// Make config file read-only to simulate write failure
	if err := os.Chmod(cfgPath, 0444); err != nil {
		t.Fatalf("failed to chmod config: %v", err)
	}
	defer os.Chmod(cfgPath, 0644) // cleanup

	// TODO: Attempt to apply new config
	// This should fail atomically - neither DB nor file should be updated

	// EXPECTED BEHAVIOR:
	// 1. Write to temp file first
	// 2. Save secrets to DB
	// 3. Atomic rename temp -> actual
	// 4. If rename fails, rollback DB changes

	t.Skip("Not implemented yet - will write after fixing the code")
}

// TestConfigApply_AtomicUpdate_DBWriteFailure verifies rollback on DB failure.
func TestConfigApply_AtomicUpdate_DBWriteFailure(t *testing.T) {
	// TODO: Test that if DB write fails, temp file is cleaned up
	t.Skip("Not implemented yet")
}

// TestConfigApply_TwoPhaseCommit verifies the two-phase commit pattern.
func TestConfigApply_TwoPhaseCommit(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")

	// Create initial config
	initialCfg := config.Default()
	if err := config.Save(cfgPath, initialCfg); err != nil {
		t.Fatalf("failed to create initial config: %v", err)
	}

	// Apply new config
	newCfg := config.Default()
	newCfg.LLM.DefaultProvider = "anthropic"

	// EXPECTED: After successful update, both file and DB should be consistent

	// Verify file was updated
	loadedCfg := config.Default()
	if err := config.Load(cfgPath, loadedCfg); err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if loadedCfg.LLM.DefaultProvider != "anthropic" {
		t.Errorf("config file not updated: got %s, want anthropic", loadedCfg.LLM.DefaultProvider)
	}

	t.Skip("Partial implementation - will complete after fixing the code")
}

// TestConfigSave_CreatesBackup verifies that a backup is created before overwrite.
func TestConfigSave_CreatesBackup(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.json")
	backupPath := cfgPath + ".backup"

	// Create initial config
	initialCfg := config.Default()
	initialCfg.LLM.DefaultProvider = "openai"
	if err := config.Save(cfgPath, initialCfg); err != nil {
		t.Fatalf("failed to create initial config: %v", err)
	}

	// Update config
	newCfg := config.Default()
	newCfg.LLM.DefaultProvider = "anthropic"

	// EXPECTED: Save should create backup before overwrite
	// if err := config.SaveAtomic(cfgPath, newCfg); err != nil {
	// 	t.Fatalf("failed to save config: %v", err)
	// }

	// Verify backup exists with old content
	if _, err := os.Stat(backupPath); err != nil {
		t.Errorf("backup file not created: %v", err)
	}

	t.Skip("Not implemented yet - SaveAtomic doesn't exist")
}
