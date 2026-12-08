package app_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
)

func TestWaitlistPublicEndpointValidatesAndDeduplicates(t *testing.T) {
	waitlistRepo := repository.NewMemoryWaitlistRepository()
	fiberApp := app.NewApp(app.Config{JWTSecret: testJWTSecret, WaitlistRepo: waitlistRepo})

	request := func(body string) *http.Response {
		req := httptest.NewRequest(http.MethodPost, "/v1/waitlist", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := fiberApp.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		return resp
	}

	resp := request(`{"contact_type":"phone","contact_value":"0812345678","note":"Pilot request"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("first request status = %d, want 201", resp.StatusCode)
	}
	resp.Body.Close()

	resp = request(`{"contact_type":"phone","contact_value":"+66812345678"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("duplicate request status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Contains(body, []byte(`"duplicate":true`)) {
		t.Fatalf("duplicate response = %s, want duplicate true", body)
	}
	if got := waitlistRepo.Count(); got != 1 {
		t.Fatalf("stored rows = %d, want 1", got)
	}
	entry, ok := waitlistRepo.Find("phone", "+66812345678")
	if !ok || entry.Note != "Pilot request" {
		t.Fatalf("stored note = %q, found=%t; want supplied note", entry.Note, ok)
	}

	resp = request(`{"contact_type":"email","contact_value":"bad"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid request status = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()

	for i := 0; i < 3; i++ {
		resp = request(`{"contact_type":"email","contact_value":"pilot` + string(rune('a'+i)) + `@example.com"}`)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("IP limit request %d status = %d, want 201", i+1, resp.StatusCode)
		}
		resp.Body.Close()
	}
	resp = request(`{"contact_type":"email","contact_value":"limit@example.com"}`)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("IP overflow status = %d, want 429", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestWaitlistPublicEndpointAcceptsLineAndEmail(t *testing.T) {
	waitlistRepo := repository.NewMemoryWaitlistRepository()
	fiberApp := app.NewApp(app.Config{JWTSecret: testJWTSecret, WaitlistRepo: waitlistRepo})

	for _, body := range []string{
		`{"contact_type":"line","contact_value":"family.line_1"}`,
		`{"contact_type":"email","contact_value":"pilot@example.com"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1/waitlist", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := fiberApp.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed for %s: %v", body, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("request status for %s = %d, want 201", body, resp.StatusCode)
		}
	}
	if got := waitlistRepo.Count(); got != 2 {
		t.Fatalf("stored rows = %d, want 2", got)
	}
}

func TestValidationSummaryPilotAdminPhoneGuard(t *testing.T) {
	guardianRepo := repository.NewMemoryGuardianRepository()
	guardian, err := guardianRepo.GetOrCreateByPhone(t.Context(), "+66812345678")
	if err != nil {
		t.Fatalf("create guardian: %v", err)
	}
	fiberApp := app.NewApp(app.Config{
		JWTSecret:        testJWTSecret,
		GuardianRepo:     guardianRepo,
		PilotAdminPhones: "+66812345678,+66819999999",
	})
	token := mustSignToken(t, guardian.ID, time.Hour)
	request := httptest.NewRequest(http.MethodGet, "/v1/validation/summary", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	resp, err := fiberApp.Test(request, -1)
	if err != nil {
		t.Fatalf("summary request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowlisted phone status = %d, want 200", resp.StatusCode)
	}

	for _, allowlist := range []string{"+66819999999", "not-a-phone"} {
		fiberApp = app.NewApp(app.Config{
			JWTSecret:        testJWTSecret,
			GuardianRepo:     guardianRepo,
			PilotAdminPhones: allowlist,
		})
		request = httptest.NewRequest(http.MethodGet, "/v1/validation/summary", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		resp, err = fiberApp.Test(request, -1)
		if err != nil {
			t.Fatalf("guarded summary request failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("allowlist %q summary status = %d, want 403", allowlist, resp.StatusCode)
		}
	}
}
