package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ValidateSystemArchive verifies the file is a readable system backup tar.gz
// and contains a valid GoClaw backup manifest.
func ValidateSystemArchive(path string) (*BackupManifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("invalid gzip archive: %w", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	var manifestData []byte

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid tar archive: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if hdr.Name != "manifest.json" {
			continue
		}
		manifestData, err = io.ReadAll(tr)
		if err != nil {
			return nil, fmt.Errorf("read manifest: %w", err)
		}
		break
	}

	if len(manifestData) == 0 {
		return nil, fmt.Errorf("manifest.json not found in archive")
	}

	var manifest BackupManifest
	if err := json.NewDecoder(bytes.NewReader(manifestData)).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if manifest.Format != "goclaw-system-backup" {
		return nil, fmt.Errorf("unsupported archive format: %q", manifest.Format)
	}
	return &manifest, nil
}

// ListSystemArchives returns all valid tar.gz system archives in dir, newest first.
func ListSystemArchives(dir string) ([]string, error) {
	dir = ResolveSystemBackupDir(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read backup dir: %w", err)
	}

	type archiveEntry struct {
		path string
		mod  int64
	}
	archives := make([]archiveEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if _, err := ValidateSystemArchive(filepath.Join(dir, name)); err != nil {
			continue
		}
		archives = append(archives, archiveEntry{path: filepath.Join(dir, name), mod: info.ModTime().UnixNano()})
	}

	sort.SliceStable(archives, func(i, j int) bool {
		if archives[i].mod == archives[j].mod {
			return archives[i].path > archives[j].path
		}
		return archives[i].mod > archives[j].mod
	})

	out := make([]string, 0, len(archives))
	for _, a := range archives {
		out = append(out, a.path)
	}
	return out, nil
}

// LatestSystemArchive returns the newest valid system archive in dir.
func LatestSystemArchive(dir string) (string, error) {
	archives, err := ListSystemArchives(dir)
	if err != nil {
		return "", err
	}
	if len(archives) == 0 {
		return "", fmt.Errorf("no valid system backup archives found in %s", ResolveSystemBackupDir(dir))
	}
	return archives[0], nil
}
