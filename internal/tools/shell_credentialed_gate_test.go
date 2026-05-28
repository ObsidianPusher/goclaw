package tools

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type stubSecureCLIStore struct {
	mu         sync.Mutex
	byName     map[string]*store.SecureCLIBinary
	lookupCalls int
}

func newStubSecureCLIStore() *stubSecureCLIStore {
	return &stubSecureCLIStore{byName: map[string]*store.SecureCLIBinary{}}
}

func (s *stubSecureCLIStore) LookupByBinary(ctx context.Context, binaryName string, agentID *uuid.UUID, userID string) (*store.SecureCLIBinary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lookupCalls++
	return s.byName[binaryName], nil
}
func (s *stubSecureCLIStore) IsRegisteredBinary(ctx context.Context, binaryName string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.byName[binaryName]
	return ok, nil
}

func (s *stubSecureCLIStore) Create(ctx context.Context, b *store.SecureCLIBinary) error { return nil }
func (s *stubSecureCLIStore) Get(ctx context.Context, id uuid.UUID) (*store.SecureCLIBinary, error) { return nil, nil }
func (s *stubSecureCLIStore) Update(ctx context.Context, id uuid.UUID, updates map[string]any) error { return nil }
func (s *stubSecureCLIStore) Delete(ctx context.Context, id uuid.UUID) error { return nil }
func (s *stubSecureCLIStore) List(ctx context.Context) ([]store.SecureCLIBinary, error) { return nil, nil }
func (s *stubSecureCLIStore) ListEnabled(ctx context.Context) ([]store.SecureCLIBinary, error) { return nil, nil }
func (s *stubSecureCLIStore) ListForAgent(ctx context.Context, agentID uuid.UUID) ([]store.SecureCLIBinary, error) {
	return nil, nil
}
func (s *stubSecureCLIStore) GetUserCredentials(ctx context.Context, binaryID uuid.UUID, userID string) (*store.SecureCLIUserCredential, error) {
	return nil, nil
}
func (s *stubSecureCLIStore) SetUserCredentials(ctx context.Context, binaryID uuid.UUID, userID string, encryptedEnv []byte) error {
	return nil
}
func (s *stubSecureCLIStore) DeleteUserCredentials(ctx context.Context, binaryID uuid.UUID, userID string) error {
	return nil
}
func (s *stubSecureCLIStore) ListUserCredentials(ctx context.Context, binaryID uuid.UUID) ([]store.SecureCLIUserCredential, error) {
	return nil, nil
}

func TestExec_NoStoreWired_FallsThrough(t *testing.T) {
	tool := NewExecTool(t.TempDir(), false)
	result := tool.Execute(context.Background(), map[string]any{"command": "echo hello"})
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "hello") {
		t.Fatalf("expected output to contain hello, got %q", result.ForLLM)
	}
}

func TestExec_RegisteredBinary_UsesCredentialedExec(t *testing.T) {
	echoPath, err := exec.LookPath("echo")
	if err != nil {
		t.Skip("echo not available on PATH")
	}
	stub := newStubSecureCLIStore()
	stub.byName["echo"] = &store.SecureCLIBinary{
		BinaryName:     "echo",
		BinaryPath:     &echoPath,
		EncryptedEnv:   []byte("{}"),
		TimeoutSeconds: 10,
	}

	tool := NewExecTool(t.TempDir(), false)
	tool.SetSecureCLIStore(stub)

	result := tool.Execute(context.Background(), map[string]any{"command": "echo hello"})
	if result.IsError {
		t.Fatalf("expected credentialed exec to succeed, got: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "hello") {
		t.Fatalf("expected output to contain hello, got %q", result.ForLLM)
	}
	stub.mu.Lock()
	calls := stub.lookupCalls
	stub.mu.Unlock()
	if calls != 1 {
		t.Fatalf("expected lookupCalls == 1, got %d", calls)
	}
}

func TestExec_CredentialedModeRejectsShellOperators(t *testing.T) {
	echoPath, err := exec.LookPath("echo")
	if err != nil {
		t.Skip("echo not available on PATH")
	}
	stub := newStubSecureCLIStore()
	stub.byName["echo"] = &store.SecureCLIBinary{
		BinaryName:     "echo",
		BinaryPath:     &echoPath,
		EncryptedEnv:   []byte("{}"),
		TimeoutSeconds: 10,
	}

	tool := NewExecTool(t.TempDir(), false)
	tool.SetSecureCLIStore(stub)

	result := tool.Execute(context.Background(), map[string]any{"command": "echo hello | cat"})
	if !result.IsError {
		t.Fatal("expected shell-operator rejection in credentialed mode")
	}
	if !strings.Contains(result.ForLLM, "Shell operators not supported") {
		t.Fatalf("unexpected error: %s", result.ForLLM)
	}
}
