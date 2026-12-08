package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
)

type failingWaitlistRepository struct{}

func (failingWaitlistRepository) CreateOnce(context.Context, domain.WaitlistEntry) (bool, error) {
	return false, errors.New("MongoDB unavailable")
}

func TestFallbackWaitlistRepositoryUsesMemoryWhenMongoFails(t *testing.T) {
	memory := NewMemoryWaitlistRepository()
	repo := NewFallbackWaitlistRepository(failingWaitlistRepository{}, memory)
	entry := domain.WaitlistEntry{ContactType: "email", ContactValue: "pilot@example.com", CreatedAt: time.Now()}
	inserted, err := repo.CreateOnce(context.Background(), entry)
	if err != nil || !inserted {
		t.Fatalf("CreateOnce = %t, %v; want memory fallback insert", inserted, err)
	}
	inserted, err = repo.CreateOnce(context.Background(), entry)
	if err != nil || inserted {
		t.Fatalf("duplicate CreateOnce = %t, %v; want idempotent fallback result", inserted, err)
	}
}
