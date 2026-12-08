package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

const alertDeliveryIdempotencyTTL = 24 * time.Hour

type lineMessagePusher interface {
	Push(context.Context, string, string) error
}
type alertIdempotencyStore interface {
	Claim(context.Context, string, time.Duration) (bool, error)
	Release(context.Context, string) error
}

type redisAlertIdempotencyStore struct{ cache repository.RedisStringClient }

func (s redisAlertIdempotencyStore) Claim(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return s.cache.SetNX(ctx, key, "1", ttl)
}
func (s redisAlertIdempotencyStore) Release(ctx context.Context, key string) error {
	return s.cache.Del(ctx, key)
}

type alertClaim struct{ expires time.Time }
type memoryAlertIdempotencyStore struct {
	mu         sync.Mutex
	keys       map[string]alertClaim
	maxEntries int
	now        func() time.Time
}

func newMemoryAlertIdempotencyStore(maxEntries int) *memoryAlertIdempotencyStore {
	return &memoryAlertIdempotencyStore{keys: make(map[string]alertClaim), maxEntries: maxEntries, now: time.Now}
}
func (s *memoryAlertIdempotencyStore) Claim(_ context.Context, key string, ttl time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, claim := range s.keys {
		if !claim.expires.After(now) {
			delete(s.keys, k)
		}
	}
	if claim, ok := s.keys[key]; ok && claim.expires.After(now) {
		return false, nil
	}
	if len(s.keys) >= s.maxEntries {
		return false, errors.New("alert idempotency store capacity reached")
	}
	s.keys[key] = alertClaim{expires: now.Add(ttl)}
	return true, nil
}
func (s *memoryAlertIdempotencyStore) Release(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.keys, key)
	return nil
}

// AlertDeliveryService owns Guardian resolution, LINE delivery, and TTL-bounded idempotency.
type AlertDeliveryService struct {
	guardians repository.GuardianRepository
	line      lineMessagePusher
	claims    alertIdempotencyStore
}

func NewAlertDeliveryService(guardians repository.GuardianRepository, line *repository.LinePushClient, cache repository.RedisStringClient) *AlertDeliveryService {
	var claims alertIdempotencyStore
	if cache != nil {
		claims = redisAlertIdempotencyStore{cache: cache}
	} else {
		claims = newMemoryAlertIdempotencyStore(10000)
	}
	return &AlertDeliveryService{guardians: guardians, line: line, claims: claims}
}

func alertDeliveryKey(msg domain.AlertMessage) string {
	return fmt.Sprintf("scamshield:alert_delivery:%s:%s:%s:%d:%d", msg.Type, msg.GuardianID, msg.CallID, msg.UsedSeconds, msg.LimitSeconds)
}

func (s *AlertDeliveryService) ProcessAlert(ctx context.Context, msg domain.AlertMessage) error {
	key := alertDeliveryKey(msg)
	claimed, err := s.claims.Claim(ctx, key, alertDeliveryIdempotencyTTL)
	if err != nil || !claimed {
		return err
	}
	guardian, err := s.guardians.GetByID(ctx, msg.GuardianID)
	if err != nil {
		return errors.Join(err, s.claims.Release(ctx, key))
	}
	if guardian.LineUserID == "" {
		return errors.Join(errors.New("Guardian has no LINE recipient"), s.claims.Release(ctx, key))
	}
	if err := s.line.Push(ctx, guardian.LineUserID, msg.Message); err != nil {
		return errors.Join(err, s.claims.Release(ctx, key))
	}
	return nil
}
