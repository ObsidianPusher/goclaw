package skills

import (
	"context"
	"testing"
)

func TestResolvePipCommand_Disabled(t *testing.T) {
	if argv, err := resolvePipCommand(context.Background()); err == nil || len(argv) != 0 {
		t.Fatalf("resolvePipCommand = %v, %v; want disabled", argv, err)
	}
}

func TestInstallSingleDep_PipRejected(t *testing.T) {
	ok, msg := InstallSingleDep(context.Background(), "pip:requests")
	if ok {
		t.Fatal("InstallSingleDep should reject pip dependencies")
	}
	if msg == "" {
		t.Fatal("InstallSingleDep should return an error message")
	}
}

func TestInstallDeps_PipRejected(t *testing.T) {
	result, err := InstallDeps(context.Background(), nil, []string{"pip:webdav3"})
	if err != nil {
		t.Fatalf("InstallDeps returned error: %v", err)
	}
	if len(result.Errors) == 0 {
		t.Fatalf("InstallDeps should report errors for pip dependencies")
	}
}
