package tools

import (
	"path/filepath"
	"strings"
)

const dreamingPathPrefix = "_system/dreaming/"

func isDreamingPath(path string) bool {
	clean := filepath.Clean(path)
	if strings.HasPrefix(clean, dreamingPathPrefix) || strings.HasPrefix(clean, "_system\\dreaming\\") {
		return true
	}
	return clean == "_system/dreaming"
}
