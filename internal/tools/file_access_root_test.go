package tools

import (
	"os"
	"testing"
)

// TestMain pins the test filesystem root to a temp directory so the existing
// TempDir-based tests stay under the same ceiling as production access checks.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "goclaw-file-root-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("TMPDIR", root); err != nil {
		panic(err)
	}
	if err := os.Setenv("GOCLAW_FILE_ACCESS_ROOT", root); err != nil {
		panic(err)
	}

	code := m.Run()
	_ = os.RemoveAll(root)
	os.Exit(code)
}
