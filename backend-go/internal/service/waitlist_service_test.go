package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/repository"
)

func TestWaitlistServiceNormalizesAndDeduplicatesContacts(t *testing.T) {
	repo := repository.NewMemoryWaitlistRepository()
	svc := NewWaitlistService(repo, func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) })

	first, err := svc.Join(context.Background(), "phone", "0812345678", "Pilot request", "192.0.2.1")
	if err != nil || first.Duplicate {
		t.Fatalf("first join = %#v, %v; want new entry", first, err)
	}
	second, err := svc.Join(context.Background(), "phone", "+66812345678", "ignored duplicate note", "192.0.2.2")
	if err != nil || !second.Duplicate {
		t.Fatalf("normalized duplicate = %#v, %v; want idempotent success", second, err)
	}
	if got := repo.Count(); got != 1 {
		t.Fatalf("stored rows = %d, want 1", got)
	}
	entry, ok := repo.Find("phone", "+66812345678")
	if !ok || entry.Note != "Pilot request" {
		t.Fatalf("stored note = %q, found=%t; want original note", entry.Note, ok)
	}
}

func TestWaitlistServiceValidatesContacts(t *testing.T) {
	svc := NewWaitlistService(repository.NewMemoryWaitlistRepository(), nil)
	tests := []struct{ kind, value string }{
		{"phone", "081234567"},
		{"phone", "+66123456789"},
		{"line", "a"},
		{"line", "bad id"},
		{"email", "not-an-email"},
		{"other", "value"},
	}
	for _, tc := range tests {
		if _, err := svc.Join(context.Background(), tc.kind, tc.value, "", "192.0.2.1"); !errors.Is(err, ErrInvalidWaitlistContact) {
			t.Errorf("Join(%q, %q) error = %v, want ErrInvalidWaitlistContact", tc.kind, tc.value, err)
		}
	}
}

func TestWaitlistServiceAcceptsEachContactType(t *testing.T) {
	svc := NewWaitlistService(repository.NewMemoryWaitlistRepository(), nil)
	for _, tc := range []struct{ kind, value string }{
		{"phone", "+66812345678"},
		{"line", "pilot.user_1"},
		{"email", "Pilot.User@example.com"},
	} {
		if _, err := svc.Join(context.Background(), tc.kind, tc.value, "", tc.kind+"-ip"); err != nil {
			t.Errorf("Join(%q, %q): %v", tc.kind, tc.value, err)
		}
	}
}

func TestWaitlistServiceRateLimitsByIPAndContact(t *testing.T) {
	var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	svc := NewWaitlistService(repository.NewMemoryWaitlistRepository(), func() time.Time { return now })
	for i := 0; i < WaitlistIPLimit; i++ {
		value := "person" + string(rune('a'+i)) + "@example.com"
		if _, err := svc.Join(context.Background(), "email", value, "", "192.0.2.1"); err != nil {
			t.Fatalf("IP request %d: %v", i+1, err)
		}
	}
	if _, err := svc.Join(context.Background(), "email", "overflow@example.com", "", "192.0.2.1"); !errors.Is(err, ErrWaitlistRateLimited) {
		t.Fatalf("IP overflow error = %v, want rate limit", err)
	}

	contactSvc := NewWaitlistService(repository.NewMemoryWaitlistRepository(), func() time.Time { return now })
	for i := 0; i < WaitlistContactLimit; i++ {
		if _, err := contactSvc.Join(context.Background(), "email", "same@example.com", "", "192.0.2."+string(rune('1'+i))); err != nil {
			t.Fatalf("contact request %d: %v", i+1, err)
		}
	}
	if _, err := contactSvc.Join(context.Background(), "email", "same@example.com", "", "192.0.2.9"); !errors.Is(err, ErrWaitlistRateLimited) {
		t.Fatalf("contact overflow error = %v, want rate limit", err)
	}
}
