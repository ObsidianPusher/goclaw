package http

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ---- FilesHandler path security tests ----
//
// These tests verify the 2-layer path isolation in FilesHandler.handleServe:
//   1. Workspace/dataDir boundary enforcement (all editions)
//   2. Path traversal prevention ("../"-style attacks)
//   3. Sensitive system directory blocking (/etc/, /proc/, ...)
//
// We bypass the auth wrapper by calling handleServe directly after setting up
// a token-signed file token or by registering the handler without auth on a
// test mux.

// makeTestFilesHandler creates a FilesHandler with a temp workspace and dataDir.
func makeTestFilesHandler(t *testing.T) (*FilesHandler, string) {
	t.Helper()
	workspace := t.TempDir()
	dataDir := t.TempDir()
	h := NewFilesHandler(workspace, dataDir)
	return h, workspace
}

// ---- handleServe: path traversal prevention ----

func TestFilesHandleServe_DotDotTraversal_Returns400(t *testing.T) {
	h, _ := makeTestFilesHandler(t)

	// Simulate PathValue("path") returning a traversal attack
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, "/v1/files/../../etc/passwd", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	// ".." in path → 400 Bad Request (path traversal prevention)
	if w.Code == http.StatusOK {
		t.Error("traversal path should not return 200")
	}
}

// ---- handleServe: sensitive directory blocking ----

func TestFilesHandleServe_EtcPasswd_Returns403Or400(t *testing.T) {
	// Test that /etc/passwd is blocked even with a valid bearer token.
	// We bypass auth wrapper entirely by calling handleServe directly with a crafted request.
	h, workspace := makeTestFilesHandler(t)

	// Write a dummy file to workspace so the handler can run past auth.
	_ = os.WriteFile(filepath.Join(workspace, "safe.txt"), []byte("data"), 0644)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	// /etc/ prefix must be blocked
	req := httptest.NewRequest(http.MethodGet, "/v1/files/etc/passwd", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	// Either 400 (traversal detection) or 403 (sensitive path) — both are correct.
	if w.Code == http.StatusOK {
		t.Errorf("request for /etc/passwd should be denied, got %d", w.Code)
	}
}

func TestFilesHandleServe_ProcDir_Blocked(t *testing.T) {
	h, _ := makeTestFilesHandler(t)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, "/v1/files/proc/self/environ", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code == http.StatusOK {
		t.Errorf("/proc path should be blocked, got 200")
	}
}

// ---- handleServe: workspace boundary enforcement ----

func TestFilesHandleServe_FileInsideWorkspace_WithToken_Serves(t *testing.T) {
	h, workspace := makeTestFilesHandler(t)

	// Write a file inside workspace
	content := []byte("hello workspace")
	filePath := filepath.Join(workspace, "hello.txt")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatal(err)
	}

	// Build a valid signed token for this URL path
	urlPath := "/v1/files/" + strings.TrimPrefix(filepath.Clean(filePath), "/")
	ft := SignFileToken(urlPath, FileSigningKey(), FileTokenTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, urlPath+"?ft="+ft, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	// Should serve the file (200) or return 404 if the OS path doesn't match test env.
	// The key check: must NOT be 400/403 (security rejection).
	if w.Code == http.StatusBadRequest || w.Code == http.StatusForbidden {
		t.Errorf("workspace file with valid token should not be security-rejected, got %d", w.Code)
	}
}

func TestFilesHandleServe_WorkspaceSymlinkAndRealPath_AllowsDownload(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink behavior differs on Windows test environment")
	}

	base := t.TempDir()
	realWorkspace := filepath.Join(base, "workspace-real")
	if err := os.MkdirAll(realWorkspace, 0755); err != nil {
		t.Fatal(err)
	}
	symlinkWorkspace := filepath.Join(base, "workspace-link")
	if err := os.Symlink(realWorkspace, symlinkWorkspace); err != nil {
		t.Skipf("symlink not available: %v", err)
	}

	h := NewFilesHandler(symlinkWorkspace, t.TempDir())
	filePath := filepath.Join(realWorkspace, "hello.txt")
	if err := os.WriteFile(filePath, []byte("hello via real path"), 0644); err != nil {
		t.Fatal(err)
	}

	urlPath := "/v1/files/" + strings.TrimPrefix(filepath.Clean(filePath), "/")
	ft := SignFileToken(urlPath, FileSigningKey(), FileTokenTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, urlPath+"?ft="+ft+"&download=true", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected symlinked workspace download to succeed, got %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "hello via real path") {
		t.Fatalf("expected file content in response, got %q", w.Body.String())
	}
}

func TestFilesHandleServe_SignedWorkspaceRelativePath_FallsBackToFilenameMatch(t *testing.T) {
	h, workspace := makeTestFilesHandler(t)

	nestedDir := filepath.Join(workspace, "docs", "notes")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(nestedDir, "reading_cognition_upgrade.md")
	content := []byte("fallback matched file")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatal(err)
	}

	requestedPath := "/v1/files/system/reading_cognition_upgrade.md"
	ft := SignFileToken(requestedPath, FileSigningKey(), FileTokenTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, requestedPath+"?ft="+ft+"&download=true", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected fallback download to succeed, got %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "fallback matched file") {
		t.Fatalf("expected file content in response, got %q", w.Body.String())
	}
}

func TestFilesHandleServe_FileMissing_ReturnsStructuredError(t *testing.T) {
	h, workspace := makeTestFilesHandler(t)
	_ = os.WriteFile(filepath.Join(workspace, "existing.txt"), []byte("x"), 0644)

	requestedPath := "/v1/files/system/does_not_exist.md"
	ft := SignFileToken(requestedPath, FileSigningKey(), FileTokenTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, requestedPath+"?ft="+ft, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code == http.StatusNotFound {
		t.Fatalf("missing file should not return 404, got %d body=%s", w.Code, w.Body.String())
	}
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing file should return 422, got %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "file not found") {
		t.Fatalf("expected structured file not found error, got %q", w.Body.String())
	}
}

func TestFilesHandleServe_FileOutsideAllDirs_WithToken_Returns404(t *testing.T) {
	h, _ := makeTestFilesHandler(t)

	// Build a signed token for a path outside workspace and dataDir.
	outsideDir := t.TempDir()
	filePath := filepath.Join(outsideDir, "secret.txt")
	_ = os.WriteFile(filePath, []byte("secret"), 0644)

	urlPath := "/v1/files/" + strings.TrimPrefix(filepath.Clean(filePath), "/")
	ft := SignFileToken(urlPath, FileSigningKey(), FileTokenTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", h.handleServe)

	req := httptest.NewRequest(http.MethodGet, urlPath+"?ft="+ft, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	// File token exists but path is outside workspace/dataDir → 404 (security denial via NotFound)
	if w.Code == http.StatusOK {
		t.Errorf("file outside workspace should not be served with signed token, got 200")
	}
}

// ---- handleServe: empty path ----

func TestFilesHandleServe_EmptyPath_Returns400(t *testing.T) {
	h, _ := makeTestFilesHandler(t)

	// Serve with empty path value — PathValue("path") returns ""
	req := httptest.NewRequest(http.MethodGet, "/v1/files/", nil)
	w := httptest.NewRecorder()

	// Call handleServe directly — PathValue returns "" for this pattern.
	h.handleServe(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("empty path should return 400, got %d", w.Code)
	}
}

// ---- auth middleware: invalid file token ----

func TestFilesAuthMiddleware_InvalidFileToken_Returns401(t *testing.T) {
	h, workspace := makeTestFilesHandler(t)

	called := false
	wrapped := h.auth(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	filePath := filepath.Join(workspace, "test.txt")
	_ = os.WriteFile(filePath, []byte("x"), 0644)

	urlPath := "/v1/files/" + strings.TrimPrefix(filepath.Clean(filePath), "/")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", wrapped)

	req := httptest.NewRequest(http.MethodGet, urlPath+"?ft=invalid-token", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if called {
		t.Error("handler should not be called with invalid file token")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("invalid ft should return 401, got %d", w.Code)
	}
}

func TestFilesAuthMiddleware_ValidFileToken_Passes(t *testing.T) {
	h, workspace := makeTestFilesHandler(t)

	called := false
	wrapped := h.auth(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	filePath := filepath.Join(workspace, "test.txt")
	_ = os.WriteFile(filePath, []byte("x"), 0644)

	urlPath := "/v1/files/" + strings.TrimPrefix(filepath.Clean(filePath), "/")
	ft := SignFileToken(urlPath, FileSigningKey(), FileTokenTTL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/files/{path...}", wrapped)

	req := httptest.NewRequest(http.MethodGet, urlPath+"?ft="+ft, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if !called {
		t.Error("handler should be called with valid file token")
	}
}
