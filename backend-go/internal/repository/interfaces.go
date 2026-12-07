package repository

import (
	"context"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
)

// PhoneBindingRepository defines the persistence contract (MongoDB system of record)
// for ProtectedSenior E.164 phone bindings.
type PhoneBindingRepository interface {
	// BindPhone atomically enforces 1:1 phone uniqueness across households and maxPerHousehold per Guardian.
	BindPhone(ctx context.Context, binding domain.PhoneBinding, maxPerHousehold int) (*domain.PhoneBinding, error)

	// ListByGuardian returns all PhoneBindings belonging to the given Guardian household.
	ListByGuardian(ctx context.Context, guardianID string) ([]domain.PhoneBinding, error)

	// FindByPhoneE164 resolves a single PhoneBinding by its normalized E.164 phone number.
	FindByPhoneE164(ctx context.Context, phoneE164 string) (*domain.PhoneBinding, error)

	// UnbindPhone removes a phone binding owned by the given Guardian household.
	UnbindPhone(ctx context.Context, guardianID, phoneE164 string) error
}

// CallerIDCache defines the Redis Cache-Aside contract mapping normalized E.164 caller_id -> guardian_id.
type CallerIDCache interface {
	// GetGuardianByCallerID looks up the owning guardian_id for an E.164 caller ID.
	GetGuardianByCallerID(ctx context.Context, phoneE164 string) (guardianID string, found bool, err error)

	// SetGuardianByCallerID writes or refreshes the caller_id -> guardian_id mapping with a TTL.
	SetGuardianByCallerID(ctx context.Context, phoneE164, guardianID string, ttl time.Duration) error

	// DeleteCallerID invalidates a caller_id entry from the cache.
	DeleteCallerID(ctx context.Context, phoneE164 string) error
}
