package repository

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/redis/go-redis/v9"
	"scam-shield-copilot/backend-go/internal/domain"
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
	SetNX(ctx context.Context, key string, value string, ttl time.Duration) (bool, error)
	Del(ctx context.Context, keys ...string) error
}

// RedisGuardianRepository implements a five-second cache-aside view of Guardian records.
type RedisGuardianRepository struct {
	cache RedisStringClient
	store GuardianRepository
	ttl   time.Duration
}

func NewRedisGuardianRepository(cache RedisStringClient, store GuardianRepository) *RedisGuardianRepository {
	return &RedisGuardianRepository{cache: cache, store: store, ttl: 5 * time.Second}
}
func guardianCacheKey(id string) string { return "scamshield:guardian:" + id }
func (r *RedisGuardianRepository) GetByID(ctx context.Context, id string) (*domain.Guardian, error) {
	if raw, err := r.cache.Get(ctx, guardianCacheKey(id)); err == nil {
		var g domain.Guardian
		if json.Unmarshal([]byte(raw), &g) == nil {
			return &g, nil
		}
	} else if !errors.Is(err, ErrCacheMiss) {
		return nil, err
	}
	g, err := r.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if raw, marshalErr := json.Marshal(g); marshalErr == nil {
		_ = r.cache.Set(ctx, guardianCacheKey(id), string(raw), r.ttl)
	}
	return g, nil
}
func (r *RedisGuardianRepository) invalidate(ctx context.Context, id string) error {
	return r.cache.Del(ctx, guardianCacheKey(id), "scamshield:guardians:all")
}
func (r *RedisGuardianRepository) GetOrCreateByPhone(ctx context.Context, phone string) (*domain.Guardian, error) {
	g, err := r.store.GetOrCreateByPhone(ctx, phone)
	if err != nil {
		return nil, err
	}
	if err := r.invalidate(ctx, g.ID); err != nil {
		return nil, err
	}
	return g, nil
}
func (r *RedisGuardianRepository) MarkRealPaidConverted(ctx context.Context, id string) error {
	if err := r.store.MarkRealPaidConverted(ctx, id); err != nil {
		return err
	}
	return r.invalidate(ctx, id)
}
func (r *RedisGuardianRepository) UpdateLineUserID(ctx context.Context, id, lineUserID string) error {
	if err := r.store.UpdateLineUserID(ctx, id, lineUserID); err != nil {
		return err
	}
	return r.invalidate(ctx, id)
}
func (r *RedisGuardianRepository) IsRealPaidConverted(ctx context.Context, id string) (bool, error) {
	g, err := r.GetByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return g.RealPaidConverted, nil
}
func (r *RedisGuardianRepository) ListAll(ctx context.Context) ([]domain.Guardian, error) {
	const key = "scamshield:guardians:all"
	if raw, err := r.cache.Get(ctx, key); err == nil {
		var guardians []domain.Guardian
		if json.Unmarshal([]byte(raw), &guardians) == nil {
			return guardians, nil
		}
	} else if !errors.Is(err, ErrCacheMiss) {
		return nil, err
	}
	guardians, err := r.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	if raw, marshalErr := json.Marshal(guardians); marshalErr == nil {
		_ = r.cache.Set(ctx, key, string(raw), r.ttl)
	}
	return guardians, nil
}

// RedisVoiceProfileRepository implements cache-aside for Mongo-backed VoiceProfile metadata.
type RedisVoiceProfileRepository struct {
	cache RedisStringClient
	store VoiceProfileRepository
	ttl   time.Duration
}

func NewRedisVoiceProfileRepository(cache RedisStringClient, store VoiceProfileRepository) *RedisVoiceProfileRepository {
	return &RedisVoiceProfileRepository{cache: cache, store: store, ttl: 5 * time.Second}
}
func voiceProfileRecordKey(id string) string { return "scamshield:voice_profile_record:" + id }
func (r *RedisVoiceProfileRepository) GetByGuardian(ctx context.Context, id string) (*domain.VoiceProfile, error) {
	if raw, err := r.cache.Get(ctx, voiceProfileRecordKey(id)); err == nil {
		var p domain.VoiceProfile
		if json.Unmarshal([]byte(raw), &p) == nil {
			return &p, nil
		}
	} else if !errors.Is(err, ErrCacheMiss) {
		return nil, err
	}
	p, err := r.store.GetByGuardian(ctx, id)
	if err != nil {
		return nil, err
	}
	if raw, marshalErr := json.Marshal(p); marshalErr == nil {
		_ = r.cache.Set(ctx, voiceProfileRecordKey(id), string(raw), r.ttl)
	}
	return p, nil
}
func (r *RedisVoiceProfileRepository) Save(ctx context.Context, p domain.VoiceProfile) (*domain.VoiceProfile, error) {
	saved, err := r.store.Save(ctx, p)
	if err != nil {
		return nil, err
	}
	if err := r.cache.Del(ctx, voiceProfileRecordKey(p.GuardianID)); err != nil {
		return nil, err
	}
	return saved, nil
}
func (r *RedisVoiceProfileRepository) DeleteByGuardian(ctx context.Context, id string) error {
	if err := r.store.DeleteByGuardian(ctx, id); err != nil {
		return err
	}
	return r.cache.Del(ctx, voiceProfileRecordKey(id))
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
	if err := r.client.Del(ctx, CallerIDCacheKey(phoneE164)); err != nil {
		return err
	}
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

// RedisVoiceProfileCache applies TTL-backed Cache-Aside to guardian -> warning object keys.
type RedisVoiceProfileCache struct{ client RedisStringClient }

func NewRedisVoiceProfileCache(client RedisStringClient) *RedisVoiceProfileCache {
	return &RedisVoiceProfileCache{client: client}
}
func (r *RedisVoiceProfileCache) GetWarningMP3Key(ctx context.Context, guardianID string) (string, bool, error) {
	v, err := r.client.Get(ctx, "scamshield:voice_profile:"+guardianID)
	if errors.Is(err, ErrCacheMiss) {
		return "", false, nil
	}
	return v, err == nil, err
}
func (r *RedisVoiceProfileCache) SetWarningMP3Key(ctx context.Context, guardianID, key string, ttl time.Duration) error {
	if err := r.client.Del(ctx, "scamshield:voice_profile:"+guardianID); err != nil {
		return err
	}
	return r.client.Set(ctx, "scamshield:voice_profile:"+guardianID, key, ttl)
}
func (r *RedisVoiceProfileCache) DeleteVoiceProfile(ctx context.Context, guardianID string) error {
	return r.client.Del(ctx, "scamshield:voice_profile:"+guardianID)
}

type RedisOTPRepository struct {
	cache    RedisStringClient
	fallback OTPRepository
	now      func() time.Time
}

func NewRedisOTPRepository(cache RedisStringClient, fallback OTPRepository) *RedisOTPRepository {
	return &RedisOTPRepository{cache: cache, fallback: fallback, now: func() time.Time { return time.Now().UTC() }}
}
func (r *RedisOTPRepository) Get(ctx context.Context, phone string) (*domain.OTPChallenge, error) {
	key := "scamshield:otp:" + phone
	if raw, err := r.cache.Get(ctx, key); err == nil {
		var v domain.OTPChallenge
		if json.Unmarshal([]byte(raw), &v) == nil {
			return &v, nil
		}
	} else if !errors.Is(err, ErrCacheMiss) {
		return nil, err
	}
	v, err := r.fallback.Get(ctx, phone)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	ttl := v.ExpiresAt.Sub(r.now())
	if v.ResendAllowedAt.After(v.ExpiresAt) {
		ttl = v.ResendAllowedAt.Sub(r.now())
	}
	if ttl > 0 {
		_ = r.cache.Set(ctx, key, string(raw), ttl)
	}
	return v, nil
}
func (r *RedisOTPRepository) Save(ctx context.Context, v domain.OTPChallenge) error {
	if err := r.fallback.Save(ctx, v); err != nil {
		return err
	}
	key := "scamshield:otp:" + v.PhoneE164
	if err := r.cache.Del(ctx, key); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ttl := v.ExpiresAt.Sub(r.now())
	if v.ResendAllowedAt.After(v.ExpiresAt) {
		ttl = v.ResendAllowedAt.Sub(r.now())
	}
	if ttl <= 0 {
		return nil
	}
	return r.cache.Set(ctx, key, string(raw), ttl)
}
func (r *RedisOTPRepository) Delete(ctx context.Context, phone string) error {
	if err := r.fallback.Delete(ctx, phone); err != nil {
		return err
	}
	return r.cache.Del(ctx, "scamshield:otp:"+phone)
}

type RedisFairUseQuotaRepository struct {
	cache    RedisStringClient
	fallback FairUseQuotaRepository
	ttl      time.Duration
}

func NewRedisFairUseQuotaRepository(cache RedisStringClient, fallback FairUseQuotaRepository) *RedisFairUseQuotaRepository {
	return &RedisFairUseQuotaRepository{cache: cache, fallback: fallback, ttl: 5 * time.Second}
}
func quotaCacheKey(id, month string) string { return "scamshield:quota:" + id + ":" + month }
func (r *RedisFairUseQuotaRepository) write(ctx context.Context, q *domain.FairUseQuota) error {
	key := quotaCacheKey(q.GuardianID, q.MonthKey)
	if err := r.cache.Del(ctx, key); err != nil {
		return err
	}
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	return r.cache.Set(ctx, key, string(raw), r.ttl)
}
func (r *RedisFairUseQuotaRepository) GetOrCreate(ctx context.Context, id, month string) (*domain.FairUseQuota, error) {
	key := quotaCacheKey(id, month)
	if raw, err := r.cache.Get(ctx, key); err == nil {
		var q domain.FairUseQuota
		if json.Unmarshal([]byte(raw), &q) == nil {
			return &q, nil
		}
	} else if !errors.Is(err, ErrCacheMiss) {
		return nil, err
	}
	q, err := r.fallback.GetOrCreate(ctx, id, month)
	if err == nil {
		_ = r.write(ctx, q)
	}
	return q, err
}
func (r *RedisFairUseQuotaRepository) AddUsageSeconds(ctx context.Context, id, month string, d int) (*domain.FairUseQuota, bool, bool, error) {
	q, a, b, err := r.fallback.AddUsageSeconds(ctx, id, month, d)
	if err != nil {
		return nil, false, false, err
	}
	if err = r.write(ctx, q); err != nil {
		return nil, false, false, err
	}
	return q, a, b, nil
}
func (r *RedisFairUseQuotaRepository) CreditSeconds(ctx context.Context, id, month string, d int) (*domain.FairUseQuota, error) {
	q, err := r.fallback.CreditSeconds(ctx, id, month, d)
	if err != nil {
		return nil, err
	}
	if err = r.write(ctx, q); err != nil {
		return nil, err
	}
	return q, nil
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

// SetNX claims an idempotency key only when absent and expires it after ttl.
func (g *GoRedisStringClient) SetNX(ctx context.Context, key string, value string, ttl time.Duration) (bool, error) {
	return g.client.SetNX(ctx, key, value, ttl).Result()
}

// Del deletes one or more keys from Redis.
func (g *GoRedisStringClient) Del(ctx context.Context, keys ...string) error {
	return g.client.Del(ctx, keys...).Err()
}

// RedisCooldownStore stores call cooldowns with an expiring key and explicit invalidation.
type RedisCooldownStore struct{ client *redis.Client }

func NewRedisCooldownStore(client *redis.Client) *RedisCooldownStore {
	return &RedisCooldownStore{client: client}
}
func (r *RedisCooldownStore) RemainingSeconds(ctx context.Context, callID string) (int, error) {
	ttl, err := r.client.TTL(ctx, "scamshield:cooldown:"+callID).Result()
	if errors.Is(err, redis.Nil) || ttl <= 0 {
		return 0, err
	}
	return int(math.Ceil(ttl.Seconds())), err
}
func (r *RedisCooldownStore) Arm(ctx context.Context, callID string, duration time.Duration) error {
	key := "scamshield:cooldown:" + callID
	if err := r.client.Del(ctx, key).Err(); err != nil {
		return err
	}
	return r.client.Set(ctx, key, "1", duration).Err()
}
