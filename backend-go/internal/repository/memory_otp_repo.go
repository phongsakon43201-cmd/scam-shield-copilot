package repository

import (
	"context"
	"sync"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
)

// MemoryOTPRepository is a thread-safe in-memory OTPRepository with an injectable clock.
type MemoryOTPRepository struct {
	mu         sync.RWMutex
	challenges map[string]domain.OTPChallenge
	nowFn      func() time.Time
}

// NewMemoryOTPRepository initializes an in-memory OTPRepository.
// When nowFn is nil, time.Now().UTC() is used.
func NewMemoryOTPRepository(nowFn func() time.Time) *MemoryOTPRepository {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &MemoryOTPRepository{
		challenges: make(map[string]domain.OTPChallenge),
		nowFn:      nowFn,
	}
}

// Get returns the active OTPChallenge for phoneE164, or domain.ErrNotFound if absent or expired.
func (r *MemoryOTPRepository) Get(_ context.Context, phoneE164 string) (*domain.OTPChallenge, error) {
	r.mu.RLock()
	ch, ok := r.challenges[phoneE164]
	r.mu.RUnlock()
	if !ok {
		return nil, domain.ErrNotFound
	}
	now := r.nowFn()
	// Expired challenges are only purged once both TTL and resend cooldown have elapsed.
	if !now.Before(ch.ExpiresAt) && !now.Before(ch.ResendAllowedAt) {
		r.mu.Lock()
		if cur, exists := r.challenges[phoneE164]; exists && cur.SentAt.Equal(ch.SentAt) {
			delete(r.challenges, phoneE164)
		}
		r.mu.Unlock()
		return nil, domain.ErrNotFound
	}
	cp := ch
	return &cp, nil
}

// Save stores or replaces the OTPChallenge for challenge.PhoneE164.
func (r *MemoryOTPRepository) Save(_ context.Context, challenge domain.OTPChallenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.challenges[challenge.PhoneE164] = challenge
	return nil
}

// Delete removes any stored OTPChallenge for phoneE164.
func (r *MemoryOTPRepository) Delete(_ context.Context, phoneE164 string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.challenges, phoneE164)
	return nil
}

// MemoryOTPSender is a thread-safe in-memory OTPSender for local development and tests.
type MemoryOTPSender struct {
	mu   sync.RWMutex
	sent map[string]string // phoneE164 -> last sent code
}

// NewMemoryOTPSender creates a new MemoryOTPSender.
func NewMemoryOTPSender() *MemoryOTPSender {
	return &MemoryOTPSender{
		sent: make(map[string]string),
	}
}

// SendOTP records the OTP code in memory.
func (s *MemoryOTPSender) SendOTP(_ context.Context, phoneE164, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent[phoneE164] = code
	return nil
}

// LastCode returns the most recent OTP sent to phoneE164.
func (s *MemoryOTPSender) LastCode(phoneE164 string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	code, ok := s.sent[phoneE164]
	return code, ok
}
