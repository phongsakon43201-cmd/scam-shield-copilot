package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
)

func TestDevCheckoutFlow(t *testing.T) {
	const guardianID = "guardian-dev-checkout"
	frontendOrigin := "https://liff.scamshield.th"
	nowFn := func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) }

	newApp := func(t *testing.T, stripeKey string, creator repository.CheckoutSessionCreator) (*repository.MemoryFairUseQuotaRepository, interface {
		Test(*http.Request, ...int) (*http.Response, error)
	}) {
		t.Helper()
		quotaRepo := repository.NewMemoryFairUseQuotaRepository()
		cfg := app.Config{
			JWTSecret:       testJWTSecret,
			StripeSecretKey: stripeKey,
			FrontendOrigin:  frontendOrigin,
			NowFn:           nowFn,
			QuotaRepo:       quotaRepo,
			GuardianRepo:    repository.NewMemoryGuardianRepository(),
			StripeEventRepo: repository.NewMemoryStripeEventRepository(),
		}
		if creator != nil {
			cfg.CheckoutCreator = creator
		}
		return quotaRepo, app.NewApp(cfg)
	}
	request := func(t *testing.T, fiberApp interface {
		Test(*http.Request, ...int) (*http.Response, error)
	}, action string) *http.Response {
		t.Helper()
		url := "/v1/billing/dev-checkout?guardian_id=" + guardianID
		if action != "" {
			url += "&action=" + action
		}
		resp, err := fiberApp.Test(httptest.NewRequest(http.MethodGet, url, nil), -1)
		if err != nil {
			t.Fatalf("GET %s failed: %v", url, err)
		}
		return resp
	}

	t.Run("Stripe configured returns 404", func(t *testing.T) {
		_, fiberApp := newApp(t, "sk_live_configured", nil)
		resp := request(t, fiberApp, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", resp.StatusCode)
		}
	})

	t.Run("non-dev checkout creator returns 404", func(t *testing.T) {
		_, fiberApp := newApp(t, "", &spyCheckoutCreator{})
		resp := request(t, fiberApp, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", resp.StatusCode)
		}
	})

	t.Run("success redirects and upgrades quota only once across retries", func(t *testing.T) {
		quotaRepo, fiberApp := newApp(t, "", nil)
		for attempt := 0; attempt < 2; attempt++ {
			resp := request(t, fiberApp, "")
			resp.Body.Close()
			if resp.StatusCode != http.StatusFound {
				t.Fatalf("attempt %d: expected 302, got %d", attempt+1, resp.StatusCode)
			}
			if got, want := resp.Header.Get("Location"), frontendOrigin+"/?tab=quota&checkout=success"; got != want {
				t.Fatalf("attempt %d: Location = %q, want %q", attempt+1, got, want)
			}
		}
		quota, err := quotaRepo.GetOrCreate(context.Background(), guardianID, "2026-12")
		if err != nil {
			t.Fatalf("load quota: %v", err)
		}
		if quota.LimitSeconds != 5100 {
			t.Fatalf("expected one +3600s upgrade (limit 5100), got %d", quota.LimitSeconds)
		}
	})

	t.Run("cancel redirects without upgrading quota", func(t *testing.T) {
		quotaRepo, fiberApp := newApp(t, "", nil)
		resp := request(t, fiberApp, "cancel")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("expected 302, got %d", resp.StatusCode)
		}
		if got, want := resp.Header.Get("Location"), frontendOrigin+"/?tab=quota&checkout=cancel"; got != want {
			t.Fatalf("Location = %q, want %q", got, want)
		}
		quota, err := quotaRepo.GetOrCreate(context.Background(), guardianID, "2026-12")
		if err != nil {
			t.Fatalf("load quota: %v", err)
		}
		if quota.LimitSeconds != 1500 {
			t.Fatalf("cancel must not upgrade quota, limit = %d", quota.LimitSeconds)
		}
	})
}
