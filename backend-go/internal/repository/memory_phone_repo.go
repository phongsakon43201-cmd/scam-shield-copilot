package repository

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"scam-shield-copilot/backend-go/internal/domain"
)

// MemoryPhoneBindingRepository is a thread-safe in-memory implementation of PhoneBindingRepository
// designed for fast, deterministic app.Test + -race execution without requiring Docker/MongoDB.
type MemoryPhoneBindingRepository struct {
	mu           sync.RWMutex
	byPhone      map[string]domain.PhoneBinding
	byGuardianID map[string][]string // guardianID -> ordered slice of phoneE164
}

// NewMemoryPhoneBindingRepository initializes an empty thread-safe in-memory PhoneBindingRepository.
func NewMemoryPhoneBindingRepository() *MemoryPhoneBindingRepository {
	return &MemoryPhoneBindingRepository{
		byPhone:      make(map[string]domain.PhoneBinding),
		byGuardianID: make(map[string][]string),
	}
}

// BindPhone atomically checks 1:1 uniqueness across all households and the per-household cap.
func (r *MemoryPhoneBindingRepository) BindPhone(_ context.Context, binding domain.PhoneBinding, maxPerHousehold int) (*domain.PhoneBinding, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.byPhone[binding.PhoneE164]; exists {
		return nil, domain.ErrPhoneAlreadyBound
	}

	existingPhones := r.byGuardianID[binding.GuardianID]
	if len(existingPhones) >= maxPerHousehold {
		return nil, domain.ErrHouseholdPhoneLimitReached
	}

	if binding.ID == "" {
		binding.ID = uuid.NewString()
	}
	if binding.CreatedAt.IsZero() {
		binding.CreatedAt = time.Now().UTC()
	}

	r.byPhone[binding.PhoneE164] = binding
	r.byGuardianID[binding.GuardianID] = append(existingPhones, binding.PhoneE164)

	cp := binding
	return &cp, nil
}

// ListByGuardian returns a snapshot of all phone bindings belonging to the given Guardian.
func (r *MemoryPhoneBindingRepository) ListByGuardian(_ context.Context, guardianID string) ([]domain.PhoneBinding, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	phones := r.byGuardianID[guardianID]
	result := make([]domain.PhoneBinding, 0, len(phones))
	for _, phone := range phones {
		if b, ok := r.byPhone[phone]; ok {
			result = append(result, b)
		}
	}
	return result, nil
}

// FindByPhoneE164 returns the PhoneBinding for a normalized E.164 phone number.
func (r *MemoryPhoneBindingRepository) FindByPhoneE164(_ context.Context, phoneE164 string) (*domain.PhoneBinding, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	b, ok := r.byPhone[phoneE164]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := b
	return &cp, nil
}

// UnbindPhone removes a phone binding belonging to the given Guardian household.
func (r *MemoryPhoneBindingRepository) UnbindPhone(_ context.Context, guardianID, phoneE164 string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	b, ok := r.byPhone[phoneE164]
	if !ok {
		return domain.ErrNotFound
	}
	if b.GuardianID != guardianID {
		return domain.ErrForbiddenHousehold
	}

	delete(r.byPhone, phoneE164)
	phones := r.byGuardianID[guardianID]
	filtered := make([]string, 0, len(phones))
	for _, p := range phones {
		if p != phoneE164 {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) == 0 {
		delete(r.byGuardianID, guardianID)
	} else {
		r.byGuardianID[guardianID] = filtered
	}
	return nil
}

// ListAllGuardianIDs returns all distinct Guardian IDs with at least one bound phone.
func (r *MemoryPhoneBindingRepository) ListAllGuardianIDs(_ context.Context) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]string, 0, len(r.byGuardianID))
	for id := range r.byGuardianID {
		ids = append(ids, id)
	}
	return ids, nil
}
