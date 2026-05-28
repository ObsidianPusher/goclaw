package webdavmount

import (
	"encoding/json"
	"testing"
)

func TestValidateSettings(t *testing.T) {
	raw := json.RawMessage(`{
		"webdav": {
			"ip": "192.168.1.10",
			"port": 80,
			"dav_suffix": "/dav",
			"username": "user",
			"password": "pass",
			"mount_name": "obsidian"
		}
	}`)
	if err := ValidateSettings(raw); err != nil {
		t.Fatalf("expected valid settings, got %v", err)
	}
}

func TestRelPath(t *testing.T) {
	abs := MountPath("obsidian") + "/vault/note.md"
	rel, ok := RelPath(abs, "obsidian")
	if !ok {
		t.Fatal("expected mount path to resolve")
	}
	if rel != "vault/note.md" {
		t.Fatalf("rel=%q, want vault/note.md", rel)
	}
}
