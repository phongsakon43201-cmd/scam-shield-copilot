package repository

import (
	"context"
	"sync"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
)

// StripeEventRecord stores an idempotency record for a processed Stripe webhook event.
type StripeEventRecord struct {
	EventID     string
	EventType   string
	GuardianID  string
	ProcessedAt time.Time
}

// MemoryStripeEventRepository enforces atomic unique event.id idempotency.
type MemoryStripeEventRepository struct {
	mu     sync.Mutex
	events map[string]StripeEventRecord
}

// NewMemoryStripeEventRepository creates a thread-safe in-memory StripeEventRepository.
func NewMemoryStripeEventRepository() *MemoryStripeEventRepository {
	return &MemoryStripeEventRepository{
		events: make(map[string]StripeEventRecord),
	}
}

// RecordOnce atomically records eventID if it has never been seen before.
// Returns true on first insertion, false on any duplicate delivery.
func (r *MemoryStripeEventRepository) RecordOnce(_ context.Context, eventID, eventType, guardianID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.events[eventID]; exists {
		return false, nil
	}
	r.events[eventID] = StripeEventRecord{
		EventID:     eventID,
		EventType:   eventType,
		GuardianID:  guardianID,
		ProcessedAt: time.Now().UTC(),
	}
	return true, nil
}

// MemoryGuardianRepository stores Guardian metadata including RealPaidConverted status.
type MemoryGuardianRepository struct {
	mu        sync.RWMutex
	guardians map[string]domain.Guardian
}

// NewMemoryGuardianRepository creates a thread-safe in-memory GuardianRepository.
func NewMemoryGuardianRepository() *MemoryGuardianRepository {
	return &MemoryGuardianRepository{
		guardians: make(map[string]domain.Guardian),
	}
}

// MarkRealPaidConverted marks the Guardian as having completed a real paid Stripe conversion.
func (r *MemoryGuardianRepository) MarkRealPaidConverted(_ context.Context, guardianID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	g, ok := r.guardians[guardianID]
	if !ok {
		g = domain.Guardian{
			ID:        guardianID,
			CreatedAt: time.Now().UTC(),
		}
	}
	g.RealPaidConverted = true
	r.guardians[guardianID] = g
	return nil
}

// IsRealPaidConverted returns whether the Guardian has completed a real paid conversion.
func (r *MemoryGuardianRepository) IsRealPaidConverted(_ context.Context, guardianID string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	g, ok := r.guardians[guardianID]
	if !ok {
		return false, nil
	}
	return g.RealPaidConverted, nil
}

// ListAll returns a snapshot of all tracked Guardians.
func (r *MemoryGuardianRepository) ListAll(_ context.Context) ([]domain.Guardian, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]domain.Guardian, 0, len(r.guardians))
	for _, g := range r.guardians {
		out = append(out, g)
	}
	return out, nil
}
