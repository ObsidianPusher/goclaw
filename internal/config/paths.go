package config

import (
	"os"
	"path/filepath"
)

// ExecutableDir returns the directory containing the running binary.
func ExecutableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// DefaultConfigPath returns the config file path relative to the executable.
func DefaultConfigPath() string {
	return filepath.Join(ExecutableDir(), "config.json")
}
