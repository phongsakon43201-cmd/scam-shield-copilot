package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/repository"
)

var testJWTSecret = []byte("test-scam-shield-jwt-secret-key")

type testEnv struct {
	repo  *repository.MemoryPhoneBindingRepository
	cache *repository.MemoryCallerIDCache
	app   interface {
		Test(req *http.Request, msTimeout ...int) (*http.Response, error)
	}
}

func newTestEnv() *testEnv {
	repo := repository.NewMemoryPhoneBindingRepository()
	cache := repository.NewMemoryCallerIDCache()
	fiberApp := app.NewApp(app.Config{
		JWTSecret:   testJWTSecret,
		PhoneRepo:   repo,
		CallerCache: cache,
	})
	return &testEnv{
		repo:  repo,
		cache: cache,
		app:   fiberApp,
	}
}

func mustSignToken(t *testing.T, guardianID string, ttl time.Duration) string {
	t.Helper()
	tok, err := middleware.SignGuardianToken(testJWTSecret, guardianID, ttl)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return tok
}

func TestHealthCheck(t *testing.T) {
	env := newTestEnv()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	resp, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatalf("health request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode health response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status ok, got %q", body["status"])
	}
}

func TestJWTMiddleware_AuthAndAntiIDOR(t *testing.T) {
	env := newTestEnv()

	t.Run("missing token returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", resp.StatusCode)
		}
	})

	t.Run("invalid token returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
		req.Header.Set("Authorization", "Bearer invalid.jwt.token")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", resp.StatusCode)
		}
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		expiredToken := mustSignToken(t, "guardian-expired", -1*time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
		req.AddCookie(&http.Cookie{Name: "_bn_token", Value: expiredToken})
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", resp.StatusCode)
		}
	})

	t.Run("valid _bn_token cookie succeeds", func(t *testing.T) {
		token := mustSignToken(t, "guardian-cookie", time.Hour)
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
		req.AddCookie(&http.Cookie{Name: "_bn_token", Value: token})
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
	})

	t.Run("valid Bearer header succeeds", func(t *testing.T) {
		token := mustSignToken(t, "guardian-bearer", time.Hour)
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
	})

	t.Run("cross-household IDOR via header returns 403", func(t *testing.T) {
		token := mustSignToken(t, "guardian-a", time.Hour)
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Guardian-ID", "guardian-b")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for cross-household header, got %d", resp.StatusCode)
		}
	})

	t.Run("cross-household IDOR via query returns 403", func(t *testing.T) {
		token := mustSignToken(t, "guardian-a", time.Hour)
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones?guardian_id=guardian-b", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for cross-household query, got %d", resp.StatusCode)
		}
	})

	t.Run("cross-household IDOR via request body returns 403", func(t *testing.T) {
		token := mustSignToken(t, "guardian-a", time.Hour)
		payload := `{"guardian_id":"guardian-b","phone_number":"0812345678","senior_name":"Mom"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones", bytes.NewBufferString(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for cross-household body, got %d", resp.StatusCode)
		}
	})
}

func TestProtectedSeniorPhoneRegistration_NormalizationLimitsUniquenessAndCache(t *testing.T) {
	env := newTestEnv()
	tokenA := mustSignToken(t, "guardian-a", time.Hour)
	tokenB := mustSignToken(t, "guardian-b", time.Hour)

	postPhone := func(token, body string) *http.Response {
		req := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("POST phones failed: %v", err)
		}
		return resp
	}

	// 1. Register Thai mobile (0812345678 -> +66812345678)
	resp1 := postPhone(tokenA, `{"phone_number":"0812345678","senior_name":"คุณแม่สมศรี","label":"mobile"}`)
	defer resp1.Body.Close()
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for first phone, got %d", resp1.StatusCode)
	}
	var created1 struct {
		GuardianID string `json:"guardian_id"`
		PhoneE164  string `json:"phone_e164"`
		SeniorName string `json:"senior_name"`
		Label      string `json:"label"`
	}
	if err := json.NewDecoder(resp1.Body).Decode(&created1); err != nil {
		t.Fatalf("decode response 1 failed: %v", err)
	}
	if created1.PhoneE164 != "+66812345678" {
		t.Fatalf("expected normalized +66812345678, got %q", created1.PhoneE164)
	}
	if created1.GuardianID != "guardian-a" {
		t.Fatalf("expected guardian-a, got %q", created1.GuardianID)
	}

	// Verify Redis Cache-Aside populated immediately
	cachedGuardian, found, err := env.cache.GetGuardianByCallerID(context.Background(), "+66812345678")
	if err != nil || !found || cachedGuardian != "guardian-a" {
		t.Fatalf("expected cache-aside hit for +66812345678 -> guardian-a, got found=%v guardian=%q err=%v", found, cachedGuardian, err)
	}

	// 2. Register Thai landline with dashes (02-123-4567 -> +6621234567) as 2nd number
	resp2 := postPhone(tokenA, `{"phone_number":"02-123-4567","senior_name":"คุณแม่สมศรี","label":"landline"}`)
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for second phone, got %d", resp2.StatusCode)
	}
	var created2 struct {
		PhoneE164 string `json:"phone_e164"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&created2); err != nil {
		t.Fatalf("decode response 2 failed: %v", err)
	}
	if created2.PhoneE164 != "+6621234567" {
		t.Fatalf("expected normalized +6621234567, got %q", created2.PhoneE164)
	}

	// 3. Enforce max 2 numbers per Guardian household
	resp3 := postPhone(tokenA, `{"phone_number":"0899998888","senior_name":"คุณพ่อ","label":"mobile"}`)
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for 3rd household phone, got %d", resp3.StatusCode)
	}

	// 4. Enforce 1:1 unique phone across households (Guardian B tries to register Guardian A's phone)
	respCross := postPhone(tokenB, `{"phone_number":"+66812345678","senior_name":"Someone","label":"mobile"}`)
	defer respCross.Body.Close()
	if respCross.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when another household binds existing number, got %d", respCross.StatusCode)
	}

	// 5. Reject invalid phone number
	respInvalid := postPhone(tokenB, `{"phone_number":"not-a-phone","senior_name":"Someone"}`)
	defer respInvalid.Body.Close()
	if respInvalid.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid phone, got %d", respInvalid.StatusCode)
	}

	// 6. GET /v1/guardian/seniors/phones returns only authenticated household's phones
	reqGetA := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
	reqGetA.Header.Set("Authorization", "Bearer "+tokenA)
	respGetA, err := env.app.Test(reqGetA, -1)
	if err != nil {
		t.Fatalf("GET phones A failed: %v", err)
	}
	defer respGetA.Body.Close()
	if respGetA.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for GET A, got %d", respGetA.StatusCode)
	}
	var listA struct {
		GuardianID string `json:"guardian_id"`
		Count      int    `json:"count"`
		MaxPhones  int    `json:"max_phones"`
		Phones     []struct {
			PhoneE164 string `json:"phone_e164"`
		} `json:"phones"`
	}
	if err := json.NewDecoder(respGetA.Body).Decode(&listA); err != nil {
		t.Fatalf("decode GET A failed: %v", err)
	}
	if listA.Count != 2 || len(listA.Phones) != 2 || listA.MaxPhones != 2 {
		t.Fatalf("expected 2 phones for guardian-a, got %+v", listA)
	}

	// Guardian B sees 0 phones (isolation)
	reqGetB := httptest.NewRequest(http.MethodGet, "/v1/guardian/seniors/phones", nil)
	reqGetB.Header.Set("Authorization", "Bearer "+tokenB)
	respGetB, err := env.app.Test(reqGetB, -1)
	if err != nil {
		t.Fatalf("GET phones B failed: %v", err)
	}
	defer respGetB.Body.Close()
	var listB struct {
		Count  int           `json:"count"`
		Phones []interface{} `json:"phones"`
	}
	if err := json.NewDecoder(respGetB.Body).Decode(&listB); err != nil {
		t.Fatalf("decode GET B failed: %v", err)
	}
	if listB.Count != 0 || len(listB.Phones) != 0 {
		t.Fatalf("expected 0 phones for guardian-b, got %+v", listB)
	}
}

func TestConcurrentRegistration_RaceSafety(t *testing.T) {
	t.Run("same phone across multiple guardians allows exactly one winner", func(t *testing.T) {
		env := newTestEnv()
		const workers = 12
		var wg sync.WaitGroup
		var mu sync.Mutex
		createdCount := 0
		conflictCount := 0
		winnerGuardian := ""

		for i := 0; i < workers; i++ {
			guardianID := fmt.Sprintf("guardian-race-%d", i)
			token := mustSignToken(t, guardianID, time.Hour)
			wg.Add(1)
			go func(gID, tok string) {
				defer wg.Done()
				payload := `{"phone_number":"0811112222","senior_name":"Senior","label":"mobile"}`
				req := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones", bytes.NewBufferString(payload))
				req.Header.Set("Authorization", "Bearer "+tok)
				req.Header.Set("Content-Type", "application/json")
				resp, err := env.app.Test(req, -1)
				if err != nil {
					t.Errorf("request failed for %s: %v", gID, err)
					return
				}
				defer resp.Body.Close()

				mu.Lock()
				defer mu.Unlock()
				switch resp.StatusCode {
				case http.StatusCreated:
					createdCount++
					winnerGuardian = gID
				case http.StatusConflict:
					conflictCount++
				default:
					t.Errorf("unexpected status %d for %s", resp.StatusCode, gID)
				}
			}(guardianID, token)
		}
		wg.Wait()

		if createdCount != 1 {
			t.Fatalf("expected exactly 1 winner, got %d", createdCount)
		}
		if conflictCount != workers-1 {
			t.Fatalf("expected %d conflicts, got %d", workers-1, conflictCount)
		}

		cachedGuardian, found, err := env.cache.GetGuardianByCallerID(context.Background(), "+66811112222")
		if err != nil || !found || cachedGuardian != winnerGuardian {
			t.Fatalf("expected cache to hold winner %q, got found=%v guardian=%q err=%v", winnerGuardian, found, cachedGuardian, err)
		}
	})

	t.Run("same guardian registering many numbers concurrently enforces max 2", func(t *testing.T) {
		env := newTestEnv()
		token := mustSignToken(t, "guardian-burst", time.Hour)
		const attempts = 10
		var wg sync.WaitGroup
		var mu sync.Mutex
		createdCount := 0
		conflictCount := 0

		for i := 0; i < attempts; i++ {
			phone := fmt.Sprintf("08200000%02d", i)
			wg.Add(1)
			go func(p string) {
				defer wg.Done()
				payload := fmt.Sprintf(`{"phone_number":%q,"senior_name":"Senior","label":"mobile"}`, p)
				req := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones", bytes.NewBufferString(payload))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				resp, err := env.app.Test(req, -1)
				if err != nil {
					t.Errorf("request failed for %s: %v", p, err)
					return
				}
				defer resp.Body.Close()

				mu.Lock()
				defer mu.Unlock()
				switch resp.StatusCode {
				case http.StatusCreated:
					createdCount++
				case http.StatusConflict:
					conflictCount++
				default:
					t.Errorf("unexpected status %d for %s", resp.StatusCode, p)
				}
			}(phone)
		}
		wg.Wait()

		if createdCount != 2 {
			t.Fatalf("expected exactly 2 phones created, got %d", createdCount)
		}
		if conflictCount != attempts-2 {
			t.Fatalf("expected %d conflicts, got %d", attempts-2, conflictCount)
		}
	})
}
