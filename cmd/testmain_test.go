package cmd

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "goclaw-cmd-file-root-")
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
