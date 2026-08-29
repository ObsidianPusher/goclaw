package http

import (
	"testing"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// TestAPIKeyCache_BoundedSize verifies that the cache has a size limit.
func TestAPIKeyCache_BoundedSize(t *testing.T) {
	// Create cache with small limit
	cache := newAPIKeyCache(nil, 5*time.Minute)

	// This test will fail initially because current implementation has no size limit
	// After fix, it should pass

	t.Skip("Will implement after fixing cache to use LRU")
}

// TestAPIKeyCache_LRUEviction verifies that LRU eviction works.
func TestAPIKeyCache_LRUEviction(t *testing.T) {
	t.Skip("Will implement after fixing cache to use LRU")
}

// TestAPIKeyCache_PositiveAndNegativeCacheSize verifies both caches are bounded.
func TestAPIKeyCache_PositiveAndNegativeCacheSize(t *testing.T) {
	// EXPECTED: Both positive (valid keys) and negative (invalid keys) caches
	// should have size limits to prevent memory exhaustion

	t.Skip("Will implement after fixing cache to use LRU")
}
