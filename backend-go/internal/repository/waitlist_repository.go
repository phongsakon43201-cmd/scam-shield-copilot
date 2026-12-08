package repository

import (
	"context"
	"errors"
	"sync"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"scam-shield-copilot/backend-go/internal/domain"
)

// MemoryWaitlistRepository is the process-local fallback for waitlist storage.
type MemoryWaitlistRepository struct {
	mu      sync.Mutex
	entries map[string]domain.WaitlistEntry
}

func NewMemoryWaitlistRepository() *MemoryWaitlistRepository {
	return &MemoryWaitlistRepository{entries: make(map[string]domain.WaitlistEntry)}
}

func waitlistKey(kind domain.WaitlistContactKind, value domain.WaitlistContactValue) string {
	return string(kind) + "\x00" + string(value)
}

func (r *MemoryWaitlistRepository) CreateOnce(ctx context.Context, entry domain.WaitlistEntry) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := waitlistKey(entry.ContactType, entry.ContactValue)
	if _, exists := r.entries[key]; exists {
		return false, nil
	}
	r.entries[key] = entry
	return true, nil
}

// Count reports the number of distinct entries; it is useful to inspect fallback state.
func (r *MemoryWaitlistRepository) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

// Find returns a stored contact for tests and local inspection.
func (r *MemoryWaitlistRepository) Find(kind domain.WaitlistContactKind, value domain.WaitlistContactValue) (domain.WaitlistEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[waitlistKey(kind, value)]
	return entry, ok
}

// MongoWaitlistRepository inserts normalized contacts into MongoDB under a unique compound index.
type MongoWaitlistRepository struct{ collection *mongo.Collection }

func NewMongoWaitlistRepository(ctx context.Context, collection *mongo.Collection) (*MongoWaitlistRepository, error) {
	index := mongo.IndexModel{
		Keys:    bson.D{{Key: "contact_type", Value: 1}, {Key: "contact_value", Value: 1}},
		Options: options.Index().SetUnique(true),
	}
	if _, err := collection.Indexes().CreateOne(ctx, index); err != nil {
		return nil, err
	}
	return &MongoWaitlistRepository{collection: collection}, nil
}

func (r *MongoWaitlistRepository) CreateOnce(ctx context.Context, entry domain.WaitlistEntry) (bool, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	_, err := r.collection.InsertOne(c, entry)
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}
	return err == nil, err
}

// FallbackWaitlistRepository uses memory storage when the configured primary store fails.
type FallbackWaitlistRepository struct {
	primary  WaitlistRepository
	fallback WaitlistRepository
}

func NewFallbackWaitlistRepository(primary, fallback WaitlistRepository) *FallbackWaitlistRepository {
	return &FallbackWaitlistRepository{primary: primary, fallback: fallback}
}

func (r *FallbackWaitlistRepository) CreateOnce(ctx context.Context, entry domain.WaitlistEntry) (bool, error) {
	if r.primary != nil {
		inserted, err := r.primary.CreateOnce(ctx, entry)
		if err == nil {
			return inserted, nil
		}
		if r.fallback == nil {
			return false, err
		}
	}
	if r.fallback == nil {
		return false, errors.New("waitlist fallback is not configured")
	}
	return r.fallback.CreateOnce(ctx, entry)
}

var _ WaitlistRepository = (*MemoryWaitlistRepository)(nil)
var _ WaitlistRepository = (*MongoWaitlistRepository)(nil)
var _ WaitlistRepository = (*FallbackWaitlistRepository)(nil)
