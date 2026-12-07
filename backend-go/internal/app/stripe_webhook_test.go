package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

var testStripeWebhookSecret = []byte("whsec_test_scam_shield_secret")

type stripeTestEnv struct {
	quotaRepo       *repository.MemoryFairUseQuotaRepository
	stripeEventRepo *repository.MemoryStripeEventRepository
	guardianRepo    *repository.MemoryGuardianRepository
	app             interface {
		Test(req *http.Request, msTimeout ...int) (*http.Response, error)
	}
}

func newStripeTestEnv() *stripeTestEnv {
	quotaRepo := repository.NewMemoryFairUseQuotaRepository()
	stripeEventRepo := repository.NewMemoryStripeEventRepository()
	guardianRepo := repository.NewMemoryGuardianRepository()

	fiberApp := app.NewApp(app.Config{
		JWTSecret:           testJWTSecret,
		StripeWebhookSecret: testStripeWebhookSecret,
		QuotaRepo:           quotaRepo,
		StripeEventRepo:     stripeEventRepo,
		GuardianRepo:        guardianRepo,
	})

	return &stripeTestEnv{
		quotaRepo:       quotaRepo,
		stripeEventRepo: stripeEventRepo,
		guardianRepo:    guardianRepo,
		app:             fiberApp,
	}
}

func TestStripeWebhook_RejectsMissingOrInvalidSignature(t *testing.T) {
	env := newStripeTestEnv()
	payload := `{"id":"evt_invalid_1","type":"checkout.session.completed"}`

	t.Run("missing signature returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 401/400 for missing signature, got %d", resp.StatusCode)
		}
	})

	t.Run("invalid signature returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Stripe-Signature", "t=1700000000,v1=deadbeef")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 401/400 for invalid signature, got %d", resp.StatusCode)
		}
	})
}

func TestStripeWebhook_IdempotentCreditAndConcurrentReplay(t *testing.T) {
	env := newStripeTestEnv()

	payloadBytes, _ := json.Marshal(map[string]any{
		"id":   "evt_plus_upgrade_001",
		"type": "checkout.session.completed",
		"data": map[string]any{
			"object": map[string]any{
				"metadata": map[string]any{
					"guardian_id": "guardian-paid",
					"plan":        "plus_60",
				},
			},
		},
	})
	sig := service.SignStripeWebhookPayload(payloadBytes, testStripeWebhookSecret, time.Now().Unix())

	// Fire 10 concurrent identical webhook deliveries to prove race-safe idempotency
	const replays = 10
	var wg sync.WaitGroup
	var mu sync.Mutex
	creditedCount := 0
	duplicateCount := 0

	for i := 0; i < replays; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(payloadBytes))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Stripe-Signature", sig)
			resp, err := env.app.Test(req, -1)
			if err != nil {
				t.Errorf("webhook request failed: %v", err)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("expected 200 OK, got %d", resp.StatusCode)
				return
			}
			var out struct {
				Status string `json:"status"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&out)

			mu.Lock()
			defer mu.Unlock()
			switch out.Status {
			case "credited":
				creditedCount++
			case "duplicate_ignored":
				duplicateCount++
			default:
				t.Errorf("unexpected webhook status %q", out.Status)
			}
		}()
	}
	wg.Wait()

	if creditedCount != 1 {
		t.Fatalf("expected exactly 1 credited response, got %d", creditedCount)
	}
	if duplicateCount != replays-1 {
		t.Fatalf("expected %d duplicate_ignored responses, got %d", replays-1, duplicateCount)
	}

	// Verify FairUseQuota credited ONCE (+3600s on top of 1500s default = 5100s)
	monthKey := time.Now().UTC().Format("2006-01")
	quota, err := env.quotaRepo.GetOrCreate(context.Background(), "guardian-paid", monthKey)
	if err != nil {
		t.Fatalf("failed to load quota: %v", err)
	}
	if quota.LimitSeconds != 1500+3600 {
		t.Fatalf("expected 5100s limit (no double credit), got %d", quota.LimitSeconds)
	}

	// Verify Guardian marked as RealPaidConverted
	converted, err := env.guardianRepo.IsRealPaidConverted(context.Background(), "guardian-paid")
	if err != nil || !converted {
		t.Fatalf("expected Guardian to be marked RealPaidConverted=true, got converted=%v err=%v", converted, err)
	}
}

type failingStripeEventRepo struct{}

func (f *failingStripeEventRepo) RecordOnce(_ context.Context, _, _, _ string) (bool, error) {
	return false, errors.New("simulated database outage")
}

func TestStripeWebhook_ErrorStatusMapping(t *testing.T) {
	t.Run("malformed json returns 400", func(t *testing.T) {
		env := newStripeTestEnv()
		badPayload := []byte(`{"id":`)
		sig := service.SignStripeWebhookPayload(badPayload, testStripeWebhookSecret, time.Now().Unix())
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(badPayload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Stripe-Signature", sig)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for malformed JSON, got %d", resp.StatusCode)
		}
	})

	t.Run("repository error returns 500", func(t *testing.T) {
		fiberApp := app.NewApp(app.Config{
			JWTSecret:           testJWTSecret,
			StripeWebhookSecret: testStripeWebhookSecret,
			StripeEventRepo:     &failingStripeEventRepo{},
		})
		payload := []byte(`{"id":"evt_repo_err_1","type":"checkout.session.completed"}`)
		sig := service.SignStripeWebhookPayload(payload, testStripeWebhookSecret, time.Now().Unix())
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Stripe-Signature", sig)
		resp, err := fiberApp.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("expected 500 for repository error, got %d", resp.StatusCode)
		}
	})
}
