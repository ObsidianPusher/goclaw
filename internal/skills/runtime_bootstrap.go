package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EnsureRuntimeShims creates the minimal executable shims needed for runtime
// package resolution. It never installs system packages; it only prepares the
// writable runtime/bin directory and python entrypoints.
func EnsureRuntimeShims(runtimeDir string) error {
	if strings.TrimSpace(runtimeDir) == "" {
		runtimeDir = runtimeDirFromExecutable()
	}
	binDir := filepath.Join(runtimeDir, "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("create runtime bin dir: %w", err)
	}
	if runtime.GOOS == "windows" {
		return ensureWindowsRuntimeShims(binDir)
	}
	return ensurePosixRuntimeShims(binDir)
}

func ensurePosixRuntimeShims(binDir string) error {
	runtimeRoot := filepath.Dir(binDir)
	pythonTarget := filepath.Join(runtimeRoot, "core", "python", "bin", "python3")
	ensure := func(name, script string) error {
		path := filepath.Join(binDir, name)
		if existing, err := os.ReadFile(path); err == nil && string(existing) == script {
			return nil
		}
		if err := os.WriteFile(path, []byte(script), 0755); err != nil {
			return fmt.Errorf("write %s shim: %w", name, err)
		}
		return nil
	}
	pythonShim := fmt.Sprintf("#!/bin/sh\nexec %q \"$@\"\n", pythonTarget)
	if err := ensure("python", pythonShim); err != nil {
		return err
	}
	if err := ensure("python3", pythonShim); err != nil {
		return err
	}
	return nil
}

func ensureWindowsRuntimeShims(binDir string) error {
	runtimeRoot := filepath.Dir(binDir)
	pythonTarget := filepath.Join(runtimeRoot, "core", "python", "bin", "python3.exe")
	write := func(name, body string) error {
		path := filepath.Join(binDir, name)
		if existing, err := os.ReadFile(path + ".cmd"); err == nil && string(existing) == body {
			return nil
		}
		return os.WriteFile(path+".cmd", []byte(body), 0644)
	}
	pythonShim := fmt.Sprintf("@echo off\r\n\"%s\" %%*\r\n", pythonTarget)
	if err := write("python", pythonShim); err != nil {
		return err
	}
	if err := write("python3", pythonShim); err != nil {
		return err
	}
	return nil
}
