package knowledgegraph

import "testing"

func TestCanonicalizeEntityType(t *testing.T) {
	tests := map[string]string{
		"People":       "person",
		"companies":    "organization",
		"project":      "project",
		"Repositories": "repo",
		" docs ":       "document",
	}
	for input, want := range tests {
		if got := canonicalizeEntityType(input); got != want {
			t.Fatalf("canonicalizeEntityType(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestProvenanceProperties(t *testing.T) {
	props := provenanceProperties(AutoIngestRequest{
		SourceType:  "vault_document",
		SourceID:    "doc-123",
		CreatedFrom: "vault",
		Title:       "Design Note",
		Path:        "memory/design.md",
		SessionKey:  "sess-1",
	}, "gpt-test")

	if props["source_type"] != "vault_document" {
		t.Fatalf("source_type = %q", props["source_type"])
	}
	if props["source_id"] != "doc-123" {
		t.Fatalf("source_id = %q", props["source_id"])
	}
	if props["created_from"] != "vault" {
		t.Fatalf("created_from = %q", props["created_from"])
	}
	if props["source_title"] != "Design Note" {
		t.Fatalf("source_title = %q", props["source_title"])
	}
	if props["source_path"] != "memory/design.md" {
		t.Fatalf("source_path = %q", props["source_path"])
	}
	if props["session_key"] != "sess-1" {
		t.Fatalf("session_key = %q", props["session_key"])
	}
	if props["extraction_model"] != "gpt-test" {
		t.Fatalf("extraction_model = %q", props["extraction_model"])
	}
}
