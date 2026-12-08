package repository

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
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
	byPhone   map[string]string // phoneE164 -> guardianID
}

// NewMemoryGuardianRepository creates a thread-safe in-memory GuardianRepository.
func NewMemoryGuardianRepository() *MemoryGuardianRepository {
	return &MemoryGuardianRepository{
		guardians: make(map[string]domain.Guardian),
		byPhone:   make(map[string]string),
	}
}

// GetOrCreateByPhone loads an existing Guardian by E.164 phone or creates a new one atomically.
func (r *MemoryGuardianRepository) GetOrCreateByPhone(_ context.Context, phoneE164 string) (*domain.Guardian, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if id, ok := r.byPhone[phoneE164]; ok {
		if g, exists := r.guardians[id]; exists {
			cp := g
			return &cp, nil
		}
	}

	g := domain.Guardian{
		ID:          "guardian-" + uuid.NewString(),
		PhoneE164:   phoneE164,
		DisplayName: phoneE164,
		CreatedAt:   time.Now().UTC(),
	}
	r.guardians[g.ID] = g
	r.byPhone[phoneE164] = g.ID
	cp := g
	return &cp, nil
}

// GetByID retrieves a Guardian by ID.
func (r *MemoryGuardianRepository) GetByID(_ context.Context, guardianID string) (*domain.Guardian, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	g, ok := r.guardians[guardianID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := g
	return &cp, nil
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

// UpdateLineUserID binds a Guardian's LINE recipient identifier.
func (r *MemoryGuardianRepository) UpdateLineUserID(_ context.Context, guardianID, lineUserID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.guardians[guardianID]
	if !ok {
		return domain.ErrNotFound
	}
	g.LineUserID = lineUserID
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
