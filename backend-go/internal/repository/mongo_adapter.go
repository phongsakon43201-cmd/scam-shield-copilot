package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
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

// MongoDriverPhoneStore adapts a *mongo.Collection to MongoPhoneStore.
type MongoDriverPhoneStore struct {
	coll *mongo.Collection
}

// NewMongoDriverPhoneStore wraps a MongoDB collection and ensures the unique phone_e164 index.
func NewMongoDriverPhoneStore(ctx context.Context, coll *mongo.Collection) (*MongoDriverPhoneStore, error) {
	idxModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "phone_e164", Value: 1}},
		Options: options.Index().SetUnique(true),
	}
	if _, err := coll.Indexes().CreateOne(ctx, idxModel); err != nil {
		return nil, err
	}
	return &MongoDriverPhoneStore{coll: coll}, nil
}

// CountByGuardian counts PhoneBindings for a Guardian in MongoDB.
func (m *MongoDriverPhoneStore) CountByGuardian(ctx context.Context, guardianID string) (int64, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	return m.coll.CountDocuments(c, bson.M{"guardian_id": guardianID})
}

// InsertOne inserts a PhoneBinding document, mapping duplicate key errors to ErrDuplicateKey.
func (m *MongoDriverPhoneStore) InsertOne(ctx context.Context, binding domain.PhoneBinding) error {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	_, err := m.coll.InsertOne(c, binding)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicateKey
	}
	return err
}

// FindByGuardian returns all PhoneBindings for a Guardian from MongoDB.
func (m *MongoDriverPhoneStore) FindByGuardian(ctx context.Context, guardianID string) ([]domain.PhoneBinding, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	cur, err := m.coll.Find(c, bson.M{"guardian_id": guardianID})
	if err != nil {
		return nil, err
	}
	defer cur.Close(c)

	var out []domain.PhoneBinding
	if err := cur.All(c, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FindOneByPhoneE164 looks up a PhoneBinding by normalized E.164 phone number.
func (m *MongoDriverPhoneStore) FindOneByPhoneE164(ctx context.Context, phoneE164 string) (*domain.PhoneBinding, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var binding domain.PhoneBinding
	err := m.coll.FindOne(c, bson.M{"phone_e164": phoneE164}).Decode(&binding)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &binding, nil
}

// DeleteByGuardianAndPhone deletes a PhoneBinding owned by guardianID.
func (m *MongoDriverPhoneStore) DeleteByGuardianAndPhone(ctx context.Context, guardianID, phoneE164 string) (int64, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	res, err := m.coll.DeleteOne(c, bson.M{"guardian_id": guardianID, "phone_e164": phoneE164})
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

// DistinctGuardianIDs returns all distinct guardian_id values in the collection.
func (m *MongoDriverPhoneStore) DistinctGuardianIDs(ctx context.Context) ([]string, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	raw, err := m.coll.Distinct(c, "guardian_id", bson.M{})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}
