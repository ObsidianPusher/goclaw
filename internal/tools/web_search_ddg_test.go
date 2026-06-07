package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDuckDuckGoSearchProviderRejectsNonOKStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("rate limited"))
	}))
	defer srv.Close()

	provider := &duckDuckGoSearchProvider{
		maxResults: 3,
		client:     srv.Client(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := provider.Search(ctx, searchParams{Query: "goclaw", Count: 1})
	if err == nil {
		t.Fatal("expected error for non-200 status, got nil")
	}
	if got := err.Error(); got == "" || got == "request failed: " {
		t.Fatalf("unexpected error: %v", err)
	}
}
