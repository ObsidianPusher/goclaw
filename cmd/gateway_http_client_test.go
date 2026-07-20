package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

func TestGatewayHTTPDoRawRetriesSafeGet(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if hits.Add(1) < 3 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()

	oldBaseResolver := gatewayBaseURLResolver
	oldTokenResolver := gatewayTokenResolver
	oldRetryCfg := gatewayHTTPRetryConfig
	t.Cleanup(func() {
		gatewayBaseURLResolver = oldBaseResolver
		gatewayTokenResolver = oldTokenResolver
		gatewayHTTPRetryConfig = oldRetryCfg
	})

	gatewayBaseURLResolver = func() string { return srv.URL }
	gatewayTokenResolver = func() string { return "" }
	gatewayHTTPRetryConfig = providersRetryConfigForTests()

	body, status, err := gatewayHTTPDoRaw(http.MethodGet, "/v1/test", nil)
	if err != nil {
		t.Fatalf("gatewayHTTPDoRaw returned error: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d", status, http.StatusOK)
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("body = %s", string(body))
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("hits = %d, want 3", got)
	}
}

func TestGatewayHTTPDoRawReturnsFinalRetryableStatusAfterRetries(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		hits.Add(1)
		http.Error(w, "still busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	oldBaseResolver := gatewayBaseURLResolver
	oldTokenResolver := gatewayTokenResolver
	oldRetryCfg := gatewayHTTPRetryConfig
	t.Cleanup(func() {
		gatewayBaseURLResolver = oldBaseResolver
		gatewayTokenResolver = oldTokenResolver
		gatewayHTTPRetryConfig = oldRetryCfg
	})

	gatewayBaseURLResolver = func() string { return srv.URL }
	gatewayTokenResolver = func() string { return "" }
	gatewayHTTPRetryConfig = providersRetryConfigForTests()

	body, status, err := gatewayHTTPDoRaw(http.MethodGet, "/v1/test", nil)
	if err != nil {
		t.Fatalf("gatewayHTTPDoRaw returned transport error: %v", err)
	}
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", status, http.StatusServiceUnavailable)
	}
	if string(body) != "still busy\n" {
		t.Fatalf("body = %q", string(body))
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("hits = %d, want 3", got)
	}
}

func TestGatewayHTTPDoRawDoesNotRetryPost(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		hits.Add(1)
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	oldBaseResolver := gatewayBaseURLResolver
	oldTokenResolver := gatewayTokenResolver
	oldRetryCfg := gatewayHTTPRetryConfig
	t.Cleanup(func() {
		gatewayBaseURLResolver = oldBaseResolver
		gatewayTokenResolver = oldTokenResolver
		gatewayHTTPRetryConfig = oldRetryCfg
	})

	gatewayBaseURLResolver = func() string { return srv.URL }
	gatewayTokenResolver = func() string { return "" }
	gatewayHTTPRetryConfig = providersRetryConfigForTests()

	_, status, err := gatewayHTTPDoRaw(http.MethodPost, "/v1/test", map[string]string{"name": "demo"})
	if err != nil {
		t.Fatalf("gatewayHTTPDoRaw returned transport error: %v", err)
	}
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", status, http.StatusServiceUnavailable)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("hits = %d, want 1", got)
	}
}

func TestGatewayHealthCheckRetriesTransientFailure(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if hits.Add(1) < 3 {
			http.Error(w, "warming up", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	oldClient := healthClient
	oldRetryCfg := gatewayHTTPRetryConfig
	t.Cleanup(func() {
		healthClient = oldClient
		gatewayHTTPRetryConfig = oldRetryCfg
	})

	healthClient = &http.Client{Timeout: 2 * time.Second}
	gatewayHTTPRetryConfig = providersRetryConfigForTests()

	if err := gatewayHealthCheck(srv.URL); err != nil {
		t.Fatalf("gatewayHealthCheck returned error: %v", err)
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("hits = %d, want 3", got)
	}
}

func TestGatewayHealthCheckReportsFinalStatusAfterRetries(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		hits.Add(1)
		http.Error(w, "warming up", http.StatusBadGateway)
	}))
	defer srv.Close()

	oldClient := healthClient
	oldRetryCfg := gatewayHTTPRetryConfig
	t.Cleanup(func() {
		healthClient = oldClient
		gatewayHTTPRetryConfig = oldRetryCfg
	})

	healthClient = &http.Client{Timeout: 2 * time.Second}
	gatewayHTTPRetryConfig = providersRetryConfigForTests()

	err := gatewayHealthCheck(srv.URL)
	if err == nil {
		t.Fatal("gatewayHealthCheck returned nil error, want status failure")
	}
	if err.Error() != "Error: gateway health check returned 502." {
		t.Fatalf("gatewayHealthCheck error = %q", err.Error())
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("hits = %d, want 3", got)
	}
}

func providersRetryConfigForTests() providers.RetryConfig {
	return providers.RetryConfig{
		Attempts: 3,
		MinDelay: time.Millisecond,
		MaxDelay: 5 * time.Millisecond,
		Jitter:   0,
	}
}
