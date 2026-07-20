package cmd

import "testing"

func TestShouldLogRuntimeMemoryLimit(t *testing.T) {
	runtimeMemoryLimitLastLogged.Store(0)

	if !shouldLogRuntimeMemoryLimit(256) {
		t.Fatal("first runtime memory limit should be logged")
	}
	if shouldLogRuntimeMemoryLimit(256) {
		t.Fatal("duplicate runtime memory limit should not be logged")
	}
	if !shouldLogRuntimeMemoryLimit(512) {
		t.Fatal("changed runtime memory limit should be logged")
	}
	if shouldLogRuntimeMemoryLimit(512) {
		t.Fatal("repeated changed runtime memory limit should not be logged")
	}
}
