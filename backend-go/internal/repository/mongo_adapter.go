package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"scam-shield-copilot/backend-go/internal/domain"
)

// ErrDuplicateKey is returned by a MongoStore when a unique index (e.g. phone_e164) is violated.
var ErrDuplicateKey = errors.New("duplicate key error")

// MongoPhoneStore defines the minimal MongoDB collection contract required by MongoPhoneBindingAdapter.
// Concrete mongo-driver collections can be adapted directly to this interface.
type MongoPhoneStore interface {
	CountByGuardian(ctx context.Context, guardianID string) (int64, error)
	InsertOne(ctx context.Context, binding domain.PhoneBinding) error
	FindByGuardian(ctx context.Context, guardianID string) ([]domain.PhoneBinding, error)
	FindOneByPhoneE164(ctx context.Context, phoneE164 string) (*domain.PhoneBinding, error)
	DeleteByGuardianAndPhone(ctx context.Context, guardianID, phoneE164 string) (deletedCount int64, err error)
	DistinctGuardianIDs(ctx context.Context) ([]string, error)
}

// MongoPhoneBindingAdapter adapts a MongoDB collection (with unique index on phone_e164)
// to the PhoneBindingRepository domain contract.
type MongoPhoneBindingAdapter struct {
	store MongoPhoneStore
}

// NewMongoPhoneBindingAdapter creates a MongoDB-backed PhoneBindingRepository.
func NewMongoPhoneBindingAdapter(store MongoPhoneStore) *MongoPhoneBindingAdapter {
	return &MongoPhoneBindingAdapter{store: store}
}

// BindPhone validates household quota and inserts the PhoneBinding document.
func (a *MongoPhoneBindingAdapter) BindPhone(ctx context.Context, binding domain.PhoneBinding, maxPerHousehold int) (*domain.PhoneBinding, error) {
	count, err := a.store.CountByGuardian(ctx, binding.GuardianID)
	if err != nil {
		return nil, err
	}
	if int(count) >= maxPerHousehold {
		return nil, domain.ErrHouseholdPhoneLimitReached
	}

	if binding.ID == "" {
		binding.ID = uuid.NewString()
	}
	if binding.CreatedAt.IsZero() {
		binding.CreatedAt = time.Now().UTC()
	}

	if err := a.store.InsertOne(ctx, binding); err != nil {
		if errors.Is(err, ErrDuplicateKey) {
			return nil, domain.ErrPhoneAlreadyBound
		}
		return nil, err
	}

	cp := binding
	return &cp, nil
}

// ListByGuardian returns all phone bindings stored in MongoDB for the given Guardian.
func (a *MongoPhoneBindingAdapter) ListByGuardian(ctx context.Context, guardianID string) ([]domain.PhoneBinding, error) {
	return a.store.FindByGuardian(ctx, guardianID)
}

// FindByPhoneE164 retrieves a phone binding by normalized E.164 phone number.
func (a *MongoPhoneBindingAdapter) FindByPhoneE164(ctx context.Context, phoneE164 string) (*domain.PhoneBinding, error) {
	return a.store.FindOneByPhoneE164(ctx, phoneE164)
}

// UnbindPhone deletes a phone binding belonging to the given Guardian.
func (a *MongoPhoneBindingAdapter) UnbindPhone(ctx context.Context, guardianID, phoneE164 string) error {
	deleted, err := a.store.DeleteByGuardianAndPhone(ctx, guardianID, phoneE164)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ListAllGuardianIDs returns all distinct Guardian IDs in MongoDB.
func (a *MongoPhoneBindingAdapter) ListAllGuardianIDs(ctx context.Context) ([]string, error) {
	return a.store.DistinctGuardianIDs(ctx)
}
