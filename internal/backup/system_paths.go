package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveSystemBackupDir returns a cleaned absolute-or-relative backup directory.
func ResolveSystemBackupDir(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = "./data/backups"
	}
	return filepath.Clean(dir)
}

// EnsureSystemBackupDir makes sure the backup directory exists.
func EnsureSystemBackupDir(dir string) error {
	return os.MkdirAll(ResolveSystemBackupDir(dir), 0755)
}

// SystemBackupFileName returns a canonical backup file name.
func SystemBackupFileName(ts string) string {
	return fmt.Sprintf("backup-%s.tar.gz", ts)
}

