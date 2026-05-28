package tools

import "testing"

func TestApplySkillPatchWithFallbacks_AlreadyApplied(t *testing.T) {
	current := "name: demo\nvalue: new\n"
	find := "value: old"
	replace := "value: new"

	got, changed := applySkillPatchWithFallbacks(current, find, replace)
	if !changed {
		t.Fatal("expected already-applied patch to be treated as success")
	}
	if got != current {
		t.Fatalf("got %q, want %q", got, current)
	}
}

func TestApplySkillPatchWithFallbacks_NoMatch(t *testing.T) {
	current := "name: demo\nvalue: other\n"
	find := "value: old"
	replace := "value: new"

	got, changed := applySkillPatchWithFallbacks(current, find, replace)
	if changed {
		t.Fatal("expected no match to be reported as unchanged")
	}
	if got != current {
		t.Fatalf("got %q, want %q", got, current)
	}
}
