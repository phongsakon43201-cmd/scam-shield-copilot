package repository

import (
	"context"
	"errors"
	"time"
)

// ErrCacheMiss signals that a key does not exist in Redis (e.g., redis.Nil).
var ErrCacheMiss = errors.New("cache miss")

// CallerIDCacheKeyPrefix namespaces all Caller ID -> Guardian ID keys in Redis.
const CallerIDCacheKeyPrefix = "scamshield:caller_id:"

// CallerIDCacheKey builds the canonical Redis key for an E.164 caller ID.
func CallerIDCacheKey(phoneE164 string) string {
	return CallerIDCacheKeyPrefix + phoneE164
}

// RedisStringClient defines the minimal Redis command surface needed by RedisCallerIDAdapter.
type RedisStringClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
}

// RedisCallerIDAdapter implements CallerIDCache against a Redis backend.
type RedisCallerIDAdapter struct {
	client RedisStringClient
}

// NewRedisCallerIDAdapter creates a Redis-backed CallerIDCache.
func NewRedisCallerIDAdapter(client RedisStringClient) *RedisCallerIDAdapter {
	return &RedisCallerIDAdapter{client: client}
}

// GetGuardianByCallerID reads caller_id -> guardian_id from Redis.
func (r *RedisCallerIDAdapter) GetGuardianByCallerID(ctx context.Context, phoneE164 string) (string, bool, error) {
	val, err := r.client.Get(ctx, CallerIDCacheKey(phoneE164))
	if err != nil {
		if errors.Is(err, ErrCacheMiss) {
			return "", false, nil
		}
		return "", false, err
	}
	return val, true, nil
}

// SetGuardianByCallerID writes caller_id -> guardian_id into Redis with the specified TTL.
func (r *RedisCallerIDAdapter) SetGuardianByCallerID(ctx context.Context, phoneE164, guardianID string, ttl time.Duration) error {
	return r.client.Set(ctx, CallerIDCacheKey(phoneE164), guardianID, ttl)
}

// DeleteCallerID invalidates caller_id in Redis.
func (r *RedisCallerIDAdapter) DeleteCallerID(ctx context.Context, phoneE164 string) error {
	return r.client.Del(ctx, CallerIDCacheKey(phoneE164))
}
