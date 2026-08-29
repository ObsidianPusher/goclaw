package http

import (
	"context"
	"log/slog"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/safego"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// cacheEntry holds a cached API key lookup result.
type cacheEntry struct {
	key       *store.APIKeyData // nil = negative cache (key not found)
	role      permissions.Role
	fetchedAt time.Time
}

// maxCacheEntries caps the total number of cache entries (positive + negative)
// to prevent memory exhaustion. Uses LRU eviction.
const maxCacheEntries = 50000

// apiKeyCache is a TTL + LRU cache for API key lookups, invalidated via pubsub.
type apiKeyCache struct {
	cache *lru.Cache[string, *cacheEntry] // LRU cache with size limit
	ttl   time.Duration
	store store.APIKeyStore
}

func newAPIKeyCache(s store.APIKeyStore, ttl time.Duration) *apiKeyCache {
	cache, err := lru.New[string, *cacheEntry](maxCacheEntries)
	if err != nil {
		// Should never happen with valid size
		panic("failed to create LRU cache: " + err.Error())
	}
	return &apiKeyCache{
		cache: cache,
		ttl:   ttl,
		store: s,
	}
}

// get returns a cached entry if it exists and is not expired.
func (c *apiKeyCache) get(hash string) (*store.APIKeyData, permissions.Role, bool) {
	entry, ok := c.cache.Get(hash)
	if !ok || time.Since(entry.fetchedAt) > c.ttl {
		return nil, "", false
	}
	return entry.key, entry.role, true
}

// getOrFetch returns a cached entry or fetches from the store on cache miss.
func (c *apiKeyCache) getOrFetch(ctx context.Context, hash string) (*store.APIKeyData, permissions.Role) {
	hashPrefix := hash
	if len(hashPrefix) > 8 {
		hashPrefix = hashPrefix[:8]
	}
	if key, role, ok := c.get(hash); ok {
		slog.Debug("api_key_cache.hit", "hash_prefix", hashPrefix)
		return key, role
	}
	slog.Debug("api_key_cache.miss", "hash_prefix", hashPrefix)

	// Cache miss — fetch from DB
	keyData, err := c.store.GetByHash(ctx, hash)
	if err != nil || keyData == nil {
		// Negative cache: avoid repeated DB misses for invalid tokens.
		// LRU handles size limits automatically (evicts oldest entries)
		c.cache.Add(hash, &cacheEntry{fetchedAt: time.Now()})
		return nil, ""
	}

	scopes := make([]permissions.Scope, len(keyData.Scopes))
	for i, s := range keyData.Scopes {
		scopes[i] = permissions.Scope(s)
	}
	role := permissions.RoleFromScopes(scopes)

	// Add to LRU cache (automatically handles eviction if full)
	c.cache.Add(hash, &cacheEntry{
		key:       keyData,
		role:      role,
		fetchedAt: time.Now(),
	})

	// Touch last-used in background (fire-and-forget with timeout)
	safego.GoWithName("touch-api-key-last-used", func() {
		tctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c.store.TouchLastUsed(tctx, keyData.ID)
	})

	return keyData, role
}

// invalidateAll clears all cached entries. Called on pubsub cache.invalidate events.
func (c *apiKeyCache) invalidateAll() {
	c.cache.Purge()
}
