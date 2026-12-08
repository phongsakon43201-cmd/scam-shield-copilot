package service

import (
	"context"
	"errors"
	"testing"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

type testLinePusher struct {
	calls int
	err   error
}

func (p *testLinePusher) Push(context.Context, string, string) error { p.calls++; return p.err }

func TestAlertDeliveryServiceDeduplicatesWithTTLStoreAndReleasesFailedDelivery(t *testing.T) {
	ctx := context.Background()
	guardians := repository.NewMemoryGuardianRepository()
	g, err := guardians.GetOrCreateByPhone(ctx, "+66812345678")
	if err != nil {
		t.Fatal(err)
	}
	if err := guardians.UpdateLineUserID(ctx, g.ID, "U123"); err != nil {
		t.Fatal(err)
	}
	line := &testLinePusher{}
	claims := newMemoryAlertIdempotencyStore(10)
	svc := &AlertDeliveryService{guardians: guardians, line: line, claims: claims}
	msg := domain.AlertMessage{Type: domain.AlertTypeCriticalRisk, GuardianID: g.ID, CallID: "call-1", Message: "alert"}
	if err := svc.ProcessAlert(ctx, msg); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessAlert(ctx, msg); err != nil {
		t.Fatal(err)
	}
	if line.calls != 1 {
		t.Fatalf("expected one push for duplicate alert, got %d", line.calls)
	}

	failedLine := &testLinePusher{err: errors.New("LINE unavailable")}
	failed := &AlertDeliveryService{guardians: guardians, line: failedLine, claims: newMemoryAlertIdempotencyStore(10)}
	if err := failed.ProcessAlert(ctx, msg); err == nil {
		t.Fatal("expected failed push to return an error")
	}
	failedLine.err = nil
	if err := failed.ProcessAlert(ctx, msg); err != nil {
		t.Fatalf("failed push claim should be released for retry: %v", err)
	}
	if failedLine.calls != 2 {
		t.Fatalf("expected retry after failure, got %d calls", failedLine.calls)
	}
}
