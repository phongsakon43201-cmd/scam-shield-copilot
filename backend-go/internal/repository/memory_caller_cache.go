package repository

import (
	"context"
	"sync"
	"time"
)

type cacheEntry struct {
	guardianID string
	expiresAt  time.Time
}

// MemoryCallerIDCache is a thread-safe in-memory Redis Cache-Aside implementation
// mapping caller_id (E.164) -> guardian_id with TTL expiration.
type MemoryCallerIDCache struct {
	mu      sync.RWMutex
	entries map[string]cacheEntry
}

// NewMemoryCallerIDCache creates a new thread-safe in-memory CallerIDCache.
func NewMemoryCallerIDCache() *MemoryCallerIDCache {
	return &MemoryCallerIDCache{
		entries: make(map[string]cacheEntry),
	}
}

// GetGuardianByCallerID returns the cached guardian_id if present and not expired.
func (c *MemoryCallerIDCache) GetGuardianByCallerID(_ context.Context, phoneE164 string) (string, bool, error) {
	key := CallerIDCacheKey(phoneE164)
	now := time.Now().UTC()

	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()

	if !ok {
		return "", false, nil
	}
	if !entry.expiresAt.IsZero() && now.After(entry.expiresAt) {
		c.mu.Lock()
		if current, exists := c.entries[key]; exists && !current.expiresAt.IsZero() && now.After(current.expiresAt) {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		return "", false, nil
	}
	return entry.guardianID, true, nil
}

// SetGuardianByCallerID stores the caller_id -> guardian_id entry with an optional TTL.
func (c *MemoryCallerIDCache) SetGuardianByCallerID(_ context.Context, phoneE164, guardianID string, ttl time.Duration) error {
	key := CallerIDCacheKey(phoneE164)
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().UTC().Add(ttl)
	}

	c.mu.Lock()
	c.entries[key] = cacheEntry{
		guardianID: guardianID,
		expiresAt:  exp,
	}
	c.mu.Unlock()
	return nil
}

// DeleteCallerID removes the caller_id entry from cache.
func (c *MemoryCallerIDCache) DeleteCallerID(_ context.Context, phoneE164 string) error {
	key := CallerIDCacheKey(phoneE164)
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
	return nil
}
