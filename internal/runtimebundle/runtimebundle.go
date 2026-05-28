package runtimebundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	manifestFileName = "runtime-manifest.json"
	coreDirName      = "core"
	sidecarSuffix    = ".runtime.tar.gz"
	bundleMagic      = "GOCLRTB1"
	bundleFooterSize = 8 + 8 + 32
)

var errNoEmbeddedBundle = errors.New("no embedded runtime bundle")

// Manifest describes the bundled runtime payload carried by the executable.
// It is intentionally small and stable so startup can compare the installed
// runtime set against the bundle without touching user-installed packages.
type Manifest struct {
	Schema        string        `json:"schema"`
	BundleVersion string        `json:"bundle_version"`
	Platform      string        `json:"platform"`
	Runtimes      []RuntimeSpec `json:"runtimes"`
	RequiredFiles []string      `json:"required_files"`
}

// RuntimeSpec describes one bundled runtime component.
type RuntimeSpec struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Entry   string `json:"entry"`
}

// EnsureInstalled makes sure the bundle carried by the executable has been
// extracted into runtimeDir. It never touches user-installed package dirs
// (pip/npm-global). It returns true when it had to install or refresh payloads.
func EnsureInstalled(runtimeDir string) (bool, error) {
	if strings.TrimSpace(runtimeDir) == "" {
		return false, nil
	}

	payload, manifest, ok, err := loadPayload()
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}

	if installed, err := readInstalledManifest(runtimeDir); err == nil {
		if manifestsEqual(canonicalizeManifest(installed), canonicalizeManifest(manifest)) && runtimeCoreReady(runtimeDir, manifest) {
			return false, nil
		}
	}

	if err := installPayload(runtimeDir, payload, manifest); err != nil {
		return false, err
	}
	return true, nil
}

func canonicalizeManifest(m Manifest) Manifest {
	sort.SliceStable(m.Runtimes, func(i, j int) bool {
		return m.Runtimes[i].Name < m.Runtimes[j].Name
	})
	sort.Strings(m.RequiredFiles)
	return m
}

func readInstalledManifest(runtimeDir string) (Manifest, error) {
	path := filepath.Join(runtimeDir, manifestFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func manifestsEqual(a, b Manifest) bool {
	if a.Schema != b.Schema || a.BundleVersion != b.BundleVersion || a.Platform != b.Platform {
		return false
	}
	if len(a.Runtimes) != len(b.Runtimes) || len(a.RequiredFiles) != len(b.RequiredFiles) {
		return false
	}
	for i := range a.Runtimes {
		if a.Runtimes[i] != b.Runtimes[i] {
			return false
		}
	}
	for i := range a.RequiredFiles {
		if a.RequiredFiles[i] != b.RequiredFiles[i] {
			return false
		}
	}
	return true
}

func runtimeCoreReady(runtimeDir string, manifest Manifest) bool {
	if len(manifest.RequiredFiles) == 0 {
		return false
	}
	for _, rel := range manifest.RequiredFiles {
		if rel == "" {
			continue
		}
		full := filepath.Join(runtimeDir, rel)
		if fi, err := os.Stat(full); err != nil || fi.IsDir() {
			return false
		}
	}
	return true
}

func installPayload(runtimeDir string, payload []byte, manifest Manifest) error {
	manifest = canonicalizeManifest(manifest)
	stage, err := os.MkdirTemp(filepath.Dir(runtimeDir), ".runtime-stage-*")
	if err != nil {
		return fmt.Errorf("create runtime stage: %w", err)
	}
	defer os.RemoveAll(stage)

	if err := untarGzInto(stage, payload); err != nil {
		return err
	}

	srcCore := filepath.Join(stage, coreDirName)
	if fi, err := os.Stat(srcCore); err != nil || !fi.IsDir() {
		return fmt.Errorf("runtime bundle missing %q directory", coreDirName)
	}

	dstCore := filepath.Join(runtimeDir, coreDirName)
	if err := os.RemoveAll(dstCore); err != nil {
		return fmt.Errorf("remove old runtime core: %w", err)
	}
	if err := copyDir(srcCore, dstCore); err != nil {
		return err
	}

	if err := os.MkdirAll(runtimeDir, 0755); err != nil {
		return fmt.Errorf("create runtime dir: %w", err)
	}
	manifestPath := filepath.Join(runtimeDir, manifestFileName)
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal runtime manifest: %w", err)
	}
	manifestData = append(manifestData, '\n')
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		return fmt.Errorf("write runtime manifest: %w", err)
	}
	return nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if err := os.RemoveAll(target); err != nil {
				return err
			}
			return os.Symlink(linkTarget, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if info, err := d.Info(); err == nil && info.Mode() != 0 {
			mode = info.Mode().Perm()
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return err
		}
		return nil
	})
}

func untarGzInto(dst string, payload []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("open runtime bundle gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read runtime bundle tar: %w", err)
		}
		if hdr == nil {
			continue
		}
		name := filepath.Clean(hdr.Name)
		if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return fmt.Errorf("runtime bundle contains invalid path %q", hdr.Name)
		}
		target := filepath.Join(dst, name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			data, err := io.ReadAll(tr)
			if err != nil {
				return err
			}
			if err := os.WriteFile(target, data, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported runtime bundle entry %q type %d", hdr.Name, hdr.Typeflag)
		}
	}
}

func loadPayload() ([]byte, Manifest, bool, error) {
	exePath, err := os.Executable()
	if err != nil {
		return nil, Manifest{}, false, fmt.Errorf("resolve executable: %w", err)
	}
	if sidecar := exePath + sidecarSuffix; sidecar != "" {
		if data, err := os.ReadFile(sidecar); err == nil {
			manifest, err := manifestFromPayload(data)
			if err != nil {
				return nil, Manifest{}, false, err
			}
			return data, manifest, true, nil
		}
	}
	data, err := embeddedPayload(exePath)
	if err != nil {
		if errors.Is(err, errNoEmbeddedBundle) {
			return nil, Manifest{}, false, nil
		}
		return nil, Manifest{}, false, err
	}
	manifest, err := manifestFromPayload(data)
	if err != nil {
		return nil, Manifest{}, false, err
	}
	return data, manifest, true, nil
}

func embeddedPayload(exePath string) ([]byte, error) {
	f, err := os.Open(exePath)
	if err != nil {
		return nil, fmt.Errorf("open executable: %w", err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat executable: %w", err)
	}
	if fi.Size() < bundleFooterSize {
		return nil, errNoEmbeddedBundle
	}
	footer := make([]byte, bundleFooterSize)
	if _, err := f.ReadAt(footer, fi.Size()-bundleFooterSize); err != nil {
		return nil, fmt.Errorf("read runtime footer: %w", err)
	}
	if string(footer[:8]) != bundleMagic {
		return nil, errNoEmbeddedBundle
	}
	size := binary.LittleEndian.Uint64(footer[8:16])
	if size == 0 || int64(size) > fi.Size()-bundleFooterSize {
		return nil, fmt.Errorf("invalid embedded runtime payload size %d", size)
	}
	offset := fi.Size() - bundleFooterSize - int64(size)
	if offset < 0 {
		return nil, fmt.Errorf("invalid embedded runtime payload offset")
	}
	payload := make([]byte, size)
	if _, err := f.ReadAt(payload, offset); err != nil {
		return nil, fmt.Errorf("read embedded runtime payload: %w", err)
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], footer[16:48]) {
		return nil, fmt.Errorf("embedded runtime payload checksum mismatch")
	}
	return payload, nil
}

func manifestFromPayload(payload []byte) (Manifest, error) {
	gz, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return Manifest{}, fmt.Errorf("open payload gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("scan payload tar: %w", err)
		}
		if hdr == nil {
			continue
		}
		if filepath.Clean(hdr.Name) != manifestFileName {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return Manifest{}, fmt.Errorf("read payload manifest: %w", err)
		}
		var manifest Manifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			return Manifest{}, fmt.Errorf("decode payload manifest: %w", err)
		}
		return canonicalizeManifest(manifest), nil
	}
	return Manifest{}, fmt.Errorf("payload missing %s", manifestFileName)
}
