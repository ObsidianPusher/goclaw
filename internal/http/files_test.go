package http

import (
	"path/filepath"
	"testing"
)

func TestIsPathInsideRejectsPrefixCollision(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	colliding := root + "2"

	if !isPathInside(root, root) {
		t.Fatal("expected root path to be allowed")
	}
	if !isPathInside(filepath.Join(root, "file.txt"), root) {
		t.Fatal("expected nested path to be allowed")
	}
	if isPathInside(colliding, root) {
		t.Fatalf("expected %q to be rejected against %q", colliding, root)
	}
	if isPathInside(filepath.Join(colliding, "file.txt"), root) {
		t.Fatalf("expected nested prefix path %q to be rejected against %q", filepath.Join(colliding, "file.txt"), root)
	}
}
