package runtimebundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallPayload(t *testing.T) {
	manifest := Manifest{
		Schema:        "goclaw.runtime.bundle/v1",
		BundleVersion: "v1",
		Platform:      "linux-musl-arm64",
		Runtimes: []RuntimeSpec{
			{Name: "python3", Version: "3.10.7", Entry: "core/python/bin/python3"},
		},
		RequiredFiles: []string{
			"core/python/bin/python3",
		},
	}

	payload := buildTestPayload(t, manifest)
	runtimeDir := t.TempDir()
	if err := installPayload(runtimeDir, payload, manifest); err != nil {
		t.Fatalf("installPayload: %v", err)
	}

	manifestPath := filepath.Join(runtimeDir, manifestFileName)
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}
	got, err := readInstalledManifest(runtimeDir)
	if err != nil {
		t.Fatalf("readInstalledManifest: %v", err)
	}
	if got.Schema != manifest.Schema || got.BundleVersion != manifest.BundleVersion || got.Platform != manifest.Platform {
		t.Fatalf("manifest mismatch: got %#v want %#v", got, manifest)
	}
	if fi, err := os.Stat(filepath.Join(runtimeDir, "core", "python", "bin", "python3")); err != nil || fi.IsDir() {
		t.Fatalf("python runtime missing: %v", err)
	}
}

func buildTestPayload(t *testing.T, manifest Manifest) []byte {
	t.Helper()
	var raw bytes.Buffer
	gz := gzip.NewWriter(&raw)
	tw := tar.NewWriter(gz)

	writeFile := func(name string, data []byte, mode int64) {
		t.Helper()
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data))}); err != nil {
			t.Fatalf("write header %s: %v", name, err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatalf("write body %s: %v", name, err)
		}
	}

	manifestData, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	writeFile(manifestFileName, manifestData, 0644)
	writeFile("core/python/bin/python3", []byte("#!/bin/sh\n"), 0755)

	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return raw.Bytes()
}
