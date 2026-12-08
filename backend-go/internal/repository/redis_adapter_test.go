package repository

import (
	"context"
	"errors"
	"scam-shield-copilot/backend-go/internal/domain"
	"testing"
	"time"
)

type stringCache struct {
	values  map[string]string
	ttl     map[string]time.Duration
	deletes int
}

func newStringCache() *stringCache {
	return &stringCache{values: map[string]string{}, ttl: map[string]time.Duration{}}
}
func (c *stringCache) Get(_ context.Context, k string) (string, error) {
	v, ok := c.values[k]
	if !ok {
		return "", ErrCacheMiss
	}
	return v, nil
}
func (c *stringCache) Set(_ context.Context, k, v string, ttl time.Duration) error {
	c.values[k] = v
	c.ttl[k] = ttl
	return nil
}
func (c *stringCache) Del(_ context.Context, keys ...string) error {
	c.deletes++
	for _, k := range keys {
		delete(c.values, k)
	}
	return nil
}

func TestRedisOTPRepositoryCachesWithTTLAndInvalidatesOnSave(t *testing.T) {
	ctx := context.Background()
	cache := newStringCache()
	memory := NewMemoryOTPRepository(nil)
	repo := NewRedisOTPRepository(cache, memory)
	challenge := domain.OTPChallenge{PhoneE164: "+66812345678", Code: "123456", SentAt: time.Now(), ExpiresAt: time.Now().Add(5 * time.Minute), ResendAllowedAt: time.Now().Add(time.Minute)}
	if err := repo.Save(ctx, challenge); err != nil {
		t.Fatal(err)
	}
	if cache.deletes != 1 || cache.ttl["scamshield:otp:"+challenge.PhoneE164] <= 0 {
		t.Fatal("OTP cache was not explicitly invalidated and assigned a TTL")
	}
	if _, err := repo.Get(ctx, challenge.PhoneE164); err != nil {
		t.Fatal(err)
	}
	challenge.Code = "654321"
	if err := repo.Save(ctx, challenge); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, challenge.PhoneE164)
	if err != nil {
		t.Fatal(err)
	}
	if got.Code != "654321" {
		t.Fatalf("stale OTP cache: %s", got.Code)
	}
	if err := repo.Delete(ctx, challenge.PhoneE164); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, challenge.PhoneE164); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected deleted OTP, got %v", err)
	}
}

func TestRedisQuotaRepositoryCachesAndInvalidatesOnMutation(t *testing.T) {
	ctx := context.Background()
	cache := newStringCache()
	repo := NewRedisFairUseQuotaRepository(cache, NewMemoryFairUseQuotaRepository())
	q, err := repo.GetOrCreate(ctx, "g", "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if cache.ttl[quotaCacheKey("g", "2026-12")] != 5*time.Second {
		t.Fatal("quota cache should expire after five seconds")
	}
	if _, _, _, err := repo.AddUsageSeconds(ctx, "g", "2026-12", 1200); err != nil {
		t.Fatal(err)
	}
	if cache.deletes != 2 {
		t.Fatalf("expected explicit invalidation before cache update, got %d DEL calls", cache.deletes)
	}
	got, err := repo.GetOrCreate(ctx, "g", "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if got.UsedSeconds != 1200 || got.LimitSeconds != q.LimitSeconds {
		t.Fatalf("stale quota cache: %#v", got)
	}
}
