package repository

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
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

// GoRedisStringClient adapts *redis.Client (go-redis/v9) to RedisStringClient.
type GoRedisStringClient struct {
	client *redis.Client
}

// NewGoRedisStringClient wraps a go-redis/v9 client.
func NewGoRedisStringClient(client *redis.Client) *GoRedisStringClient {
	return &GoRedisStringClient{client: client}
}

// Get retrieves a string key from Redis, mapping redis.Nil to ErrCacheMiss.
func (g *GoRedisStringClient) Get(ctx context.Context, key string) (string, error) {
	val, err := g.client.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", ErrCacheMiss
		}
		return "", err
	}
	return val, nil
}

// Set writes a string key to Redis with TTL.
func (g *GoRedisStringClient) Set(ctx context.Context, key string, value string, ttl time.Duration) error {
	return g.client.Set(ctx, key, value, ttl).Err()
}

// Del deletes one or more keys from Redis.
func (g *GoRedisStringClient) Del(ctx context.Context, keys ...string) error {
	return g.client.Del(ctx, keys...).Err()
}
