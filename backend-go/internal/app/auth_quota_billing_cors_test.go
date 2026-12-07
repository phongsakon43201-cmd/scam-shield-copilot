package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/repository"
)

type spyOTPSender struct {
	mu    sync.Mutex
	codes map[string]string
	calls int
}

func newSpyOTPSender() *spyOTPSender {
	return &spyOTPSender{codes: make(map[string]string)}
}

func (s *spyOTPSender) SendOTP(_ context.Context, phoneE164, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[phoneE164] = code
	s.calls++
	return nil
}

func (s *spyOTPSender) codeFor(phoneE164 string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.codes[phoneE164]
}

type spyCheckoutCreator struct {
	mu       sync.Mutex
	lastReq  repository.CheckoutSessionInput
	callCnt  int
	resultID string
	resultUR string
}

func (s *spyCheckoutCreator) CreateCheckoutSession(_ context.Context, input repository.CheckoutSessionInput) (*repository.CheckoutSessionOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastReq = input
	s.callCnt++
	id := s.resultID
	if id == "" {
		id = "cs_test_plus_60_001"
	}
	u := s.resultUR
	if u == "" {
		u = "https://checkout.stripe.com/c/pay/" + id
	}
	return &repository.CheckoutSessionOutput{
		SessionID:   id,
		CheckoutURL: u,
	}, nil
}

type authQuotaBillingEnv struct {
	clockMu         sync.Mutex
	now             time.Time
	otpRepo         *repository.MemoryOTPRepository
	otpSender       *spyOTPSender
	guardianRepo    *repository.MemoryGuardianRepository
	quotaRepo       *repository.MemoryFairUseQuotaRepository
	checkoutCreator *spyCheckoutCreator
	sseBroker       *sse.Broker
	app             interface {
		Test(req *http.Request, msTimeout ...int) (*http.Response, error)
	}
}

func newAuthQuotaBillingEnv(frontendOrigin string) *authQuotaBillingEnv {
	env := &authQuotaBillingEnv{
		now:             time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC),
		otpSender:       newSpyOTPSender(),
		guardianRepo:    repository.NewMemoryGuardianRepository(),
		quotaRepo:       repository.NewMemoryFairUseQuotaRepository(),
		checkoutCreator: &spyCheckoutCreator{},
		sseBroker:       sse.NewBroker(),
	}
	nowFn := func() time.Time {
		env.clockMu.Lock()
		defer env.clockMu.Unlock()
		return env.now
	}
	env.otpRepo = repository.NewMemoryOTPRepository(nowFn)
	env.app = app.NewApp(app.Config{
		JWTSecret:       testJWTSecret,
		FrontendOrigin:  frontendOrigin,
		NowFn:           nowFn,
		OTPRepo:         env.otpRepo,
		OTPSender:       env.otpSender,
		GuardianRepo:    env.guardianRepo,
		QuotaRepo:       env.quotaRepo,
		CheckoutCreator: env.checkoutCreator,
		SSEBroker:       env.sseBroker,
	})
	return env
}

func (e *authQuotaBillingEnv) advance(d time.Duration) {
	e.clockMu.Lock()
	e.now = e.now.Add(d)
	e.clockMu.Unlock()
}

func TestOTPAuth_RequestCooldownVerifyMaxAttemptsTTLAndCookieSSE(t *testing.T) {
	env := newAuthQuotaBillingEnv("https://liff.scamshield.th")

	t.Run("invalid phone rejected with 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"not-a-phone"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", resp.StatusCode)
		}
	})

	t.Run("request OTP enforces 60s resend cooldown and omits dev_otp when custom OTPSender is wired", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"0812345678"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request OTP failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		var body map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body["status"] != "sent" || body["phone_e164"] != "+66812345678" {
			t.Fatalf("unexpected OTP request response: %+v", body)
		}
		if body["expires_in_sec"] != float64(300) || body["cooldown_sec"] != float64(60) {
			t.Fatalf("expected expires_in_sec=300 and cooldown_sec=60, got %+v", body)
		}
		if _, hasDevOTP := body["dev_otp"]; hasDevOTP {
			t.Fatalf("expected dev_otp to be omitted when custom OTPSender is wired")
		}

		code := env.otpSender.codeFor("+66812345678")
		if len(code) != 6 {
			t.Fatalf("expected 6-digit OTP sent to spy sender, got %q", code)
		}

		// Immediate resend -> 429 OTP_COOLDOWN with retry_after_sec
		env.advance(20 * time.Second)
		retryReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"081-234-5678"}`))
		retryReq.Header.Set("Content-Type", "application/json")
		retryResp, err := env.app.Test(retryReq, -1)
		if err != nil {
			t.Fatalf("resend request failed: %v", err)
		}
		defer retryResp.Body.Close()
		if retryResp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("expected 429 OTP_COOLDOWN, got %d", retryResp.StatusCode)
		}
		var errBody map[string]any
		_ = json.NewDecoder(retryResp.Body).Decode(&errBody)
		if errBody["error_code"] != "OTP_COOLDOWN" {
			t.Fatalf("expected error_code OTP_COOLDOWN, got %+v", errBody)
		}
		if rem, ok := errBody["retry_after_sec"].(float64); !ok || rem != 40 {
			t.Fatalf("expected retry_after_sec=40, got %+v", errBody["retry_after_sec"])
		}

		// Advance past 60s cooldown -> resend succeeds
		env.advance(41 * time.Second)
		againReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"0812345678"}`))
		againReq.Header.Set("Content-Type", "application/json")
		againResp, err := env.app.Test(againReq, -1)
		if err != nil {
			t.Fatalf("post-cooldown request failed: %v", err)
		}
		defer againResp.Body.Close()
		if againResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 after cooldown, got %d", againResp.StatusCode)
		}
	})

	t.Run("max 5 failed verify attempts locks challenge and rejects even the real OTP", func(t *testing.T) {
		phone := "0891112222"
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"`+phone+`"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("request OTP failed: err=%v resp=%v", err, resp)
		}
		resp.Body.Close()

		realOTP := env.otpSender.codeFor("+66891112222")
		wrongOTP := "000000"
		if wrongOTP == realOTP {
			wrongOTP = "999999"
		}

		for attempt := 1; attempt <= 5; attempt++ {
			vReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
				bytes.NewBufferString(`{"phone":"`+phone+`","otp":"`+wrongOTP+`"}`))
			vReq.Header.Set("Content-Type", "application/json")
			vResp, err := env.app.Test(vReq, -1)
			if err != nil {
				t.Fatalf("verify attempt %d failed: %v", attempt, err)
			}
			var vBody map[string]any
			_ = json.NewDecoder(vResp.Body).Decode(&vBody)
			vResp.Body.Close()

			if attempt < 5 {
				if vResp.StatusCode != http.StatusUnauthorized || vBody["error_code"] != "OTP_INVALID_OR_EXPIRED" {
					t.Fatalf("attempt %d: expected 401 OTP_INVALID_OR_EXPIRED, got %d %+v", attempt, vResp.StatusCode, vBody)
				}
			} else {
				if vResp.StatusCode != http.StatusTooManyRequests || vBody["error_code"] != "OTP_MAX_ATTEMPTS" {
					t.Fatalf("attempt 5: expected 429 OTP_MAX_ATTEMPTS, got %d %+v", vResp.StatusCode, vBody)
				}
			}
		}

		// 6th attempt with the previously real OTP must still be rejected as locked (429)
		lockedReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
			bytes.NewBufferString(`{"phone":"`+phone+`","otp":"`+realOTP+`"}`))
		lockedReq.Header.Set("Content-Type", "application/json")
		lockedResp, err := env.app.Test(lockedReq, -1)
		if err != nil {
			t.Fatalf("locked verify failed: %v", err)
		}
		defer lockedResp.Body.Close()
		if lockedResp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("expected 429 after challenge lock, got %d", lockedResp.StatusCode)
		}
	})

	t.Run("expired OTP after 5 minutes returns 401 OTP_INVALID_OR_EXPIRED", func(t *testing.T) {
		phone := "0893334444"
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"`+phone+`"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("request OTP failed: err=%v resp=%v", err, resp)
		}
		resp.Body.Close()

		realOTP := env.otpSender.codeFor("+66893334444")
		env.advance(5*time.Minute + time.Second)

		vReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
			bytes.NewBufferString(`{"phone":"`+phone+`","otp":"`+realOTP+`"}`))
		vReq.Header.Set("Content-Type", "application/json")
		vResp, err := env.app.Test(vReq, -1)
		if err != nil {
			t.Fatalf("verify expired OTP failed: %v", err)
		}
		defer vResp.Body.Close()
		if vResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for expired OTP, got %d", vResp.StatusCode)
		}
		var body map[string]any
		_ = json.NewDecoder(vResp.Body).Decode(&body)
		if body["error_code"] != "OTP_INVALID_OR_EXPIRED" {
			t.Fatalf("expected OTP_INVALID_OR_EXPIRED, got %+v", body)
		}
	})

	t.Run("valid OTP creates Guardian, sets HttpOnly SameSite=Lax _bn_token cookie, and authenticates SSE + API", func(t *testing.T) {
		phone := "0815556666"
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"`+phone+`"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("request OTP failed: err=%v resp=%v", err, resp)
		}
		resp.Body.Close()

		realOTP := env.otpSender.codeFor("+66815556666")
		vReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
			bytes.NewBufferString(`{"phone":"`+phone+`","otp":"`+realOTP+`"}`))
		vReq.Header.Set("Content-Type", "application/json")
		vResp, err := env.app.Test(vReq, -1)
		if err != nil {
			t.Fatalf("verify OTP failed: %v", err)
		}
		defer vResp.Body.Close()
		if vResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on valid OTP, got %d", vResp.StatusCode)
		}

		var vBody struct {
			Token    string          `json:"token"`
			Guardian domain.Guardian `json:"guardian"`
		}
		if err := json.NewDecoder(vResp.Body).Decode(&vBody); err != nil {
			t.Fatalf("decode verify response: %v", err)
		}
		if vBody.Token == "" || vBody.Guardian.ID == "" || vBody.Guardian.PhoneE164 != "+66815556666" {
			t.Fatalf("unexpected verify response: %+v", vBody)
		}

		// Verify Set-Cookie header attributes: _bn_token, HttpOnly, SameSite=Lax, Path=/, Max-Age=86400
		var authCookie *http.Cookie
		for _, ck := range vResp.Cookies() {
			if ck.Name == middleware.CookieTokenName {
				authCookie = ck
				break
			}
		}
		if authCookie == nil {
			t.Fatalf("expected %s cookie to be set", middleware.CookieTokenName)
		}
		if authCookie.Value != vBody.Token || !authCookie.HttpOnly || authCookie.SameSite != http.SameSiteLaxMode || authCookie.Path != "/" || authCookie.MaxAge != 86400 {
			t.Fatalf("unexpected cookie attributes: %+v", authCookie)
		}

		// Replay of same OTP must fail with 401
		replayReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
			bytes.NewBufferString(`{"phone":"`+phone+`","otp":"`+realOTP+`"}`))
		replayReq.Header.Set("Content-Type", "application/json")
		replayResp, err := env.app.Test(replayReq, -1)
		if err != nil {
			t.Fatalf("replay verify failed: %v", err)
		}
		replayResp.Body.Close()
		if replayResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on replayed OTP, got %d", replayResp.StatusCode)
		}

		// Cookie-only auth on SSE endpoint (native EventSource pattern — no Authorization header)
		var receivedEvt domain.SSEAlertEvent
		var sseErr error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			sseReq := httptest.NewRequest(http.MethodGet, "/v1/guardian/alerts/stream?max_events=1", nil)
			sseReq.AddCookie(&http.Cookie{Name: middleware.CookieTokenName, Value: authCookie.Value})
			sseResp, err := env.app.Test(sseReq, -1)
			if err != nil {
				sseErr = err
				return
			}
			defer sseResp.Body.Close()
			if sseResp.StatusCode != http.StatusOK {
				t.Errorf("expected 200 on cookie-authenticated SSE, got %d", sseResp.StatusCode)
				return
			}
			scanner := bufio.NewScanner(sseResp.Body)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.HasPrefix(line, "data: ") {
					_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &receivedEvt)
				}
			}
		}()

		deadline := time.Now().Add(2 * time.Second)
		for env.sseBroker.SubscriberCount(vBody.Guardian.ID) == 0 {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for cookie-auth SSE subscriber")
			}
			time.Sleep(5 * time.Millisecond)
		}

		env.sseBroker.Publish(vBody.Guardian.ID, domain.SSEAlertEvent{
			EventType:  "HIGH_RISK_SCAM",
			CallID:     "call-cookie-sse-1",
			GuardianID: vBody.Guardian.ID,
			RiskScore:  85,
			RiskTier:   domain.RiskTierHigh,
			Timestamp:  time.Now().UTC(),
		})
		wg.Wait()
		if sseErr != nil {
			t.Fatalf("SSE stream error: %v", sseErr)
		}
		if receivedEvt.CallID != "call-cookie-sse-1" {
			t.Fatalf("expected SSE event for call-cookie-sse-1, got %+v", receivedEvt)
		}
	})
}

func TestOTPAuth_DefaultMemoryModeExposesDevOTP(t *testing.T) {
	fiberApp := app.NewApp(app.Config{
		JWTSecret: testJWTSecret,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"0817778888"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := fiberApp.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var body struct {
		Status string `json:"status"`
		DevOTP string `json:"dev_otp"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body.Status != "sent" || len(body.DevOTP) != 6 {
		t.Fatalf("expected 6-digit dev_otp in default memory mode, got %+v", body)
	}

	// Verify using dev_otp succeeds
	vReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
		bytes.NewBufferString(`{"phone":"0817778888","otp":"`+body.DevOTP+`"}`))
	vReq.Header.Set("Content-Type", "application/json")
	vResp, err := fiberApp.Test(vReq, -1)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	defer vResp.Body.Close()
	if vResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 verifying dev_otp, got %d", vResp.StatusCode)
	}
}

func TestGuardianQuotaAndBillingCheckout(t *testing.T) {
	env := newAuthQuotaBillingEnv("https://liff.scamshield.th")
	guardianID := "guardian-quota-01"
	token := mustSignToken(t, guardianID, time.Hour)

	t.Run("GET /v1/guardian/quota requires JWT", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/quota", nil)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
		}
	})

	t.Run("GET /v1/guardian/quota creates default 25m/1500s quota and reflects usage + Plus upgrade", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/quota", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("GET quota failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		var q map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&q)
		if q["guardian_id"] != guardianID || q["month_key"] != "2026-12" {
			t.Fatalf("unexpected identity/month: %+v", q)
		}
		if q["used_seconds"] != float64(0) || q["limit_seconds"] != float64(1500) || q["grace_max_seconds"] != float64(300) {
			t.Fatalf("unexpected default seconds: %+v", q)
		}
		if q["used_minutes"] != float64(0) || q["limit_minutes"] != float64(25) || q["percent_used"] != float64(0) {
			t.Fatalf("unexpected default minutes/percent: %+v", q)
		}
		if q["in_grace_eligible"] != true || q["plan_tier"] != "free" {
			t.Fatalf("expected in_grace_eligible=true and plan_tier=free, got %+v", q)
		}

		// Record 1200s (20 minutes = 80%) usage
		_, _, _, _ = env.quotaRepo.AddUsageSeconds(context.Background(), guardianID, "2026-12", 1200)
		req80 := httptest.NewRequest(http.MethodGet, "/v1/guardian/quota", nil)
		req80.AddCookie(&http.Cookie{Name: middleware.CookieTokenName, Value: token})
		resp80, err := env.app.Test(req80, -1)
		if err != nil {
			t.Fatalf("GET quota at 80%% failed: %v", err)
		}
		defer resp80.Body.Close()
		var q80 map[string]any
		_ = json.NewDecoder(resp80.Body).Decode(&q80)
		if q80["used_seconds"] != float64(1200) || q80["used_minutes"] != float64(20) || q80["percent_used"] != float64(80) {
			t.Fatalf("expected 80%% usage metrics, got %+v", q80)
		}

		// Simulate Plus upgrade (+3600s + paid conversion)
		_, _ = env.quotaRepo.CreditSeconds(context.Background(), guardianID, "2026-12", 3600)
		_ = env.guardianRepo.MarkRealPaidConverted(context.Background(), guardianID)
		reqPlus := httptest.NewRequest(http.MethodGet, "/v1/guardian/quota", nil)
		reqPlus.Header.Set("Authorization", "Bearer "+token)
		respPlus, err := env.app.Test(reqPlus, -1)
		if err != nil {
			t.Fatalf("GET quota after upgrade failed: %v", err)
		}
		defer respPlus.Body.Close()
		var qPlus map[string]any
		_ = json.NewDecoder(respPlus.Body).Decode(&qPlus)
		if qPlus["limit_seconds"] != float64(5100) || qPlus["limit_minutes"] != float64(85) || qPlus["plan_tier"] != "plus_60" {
			t.Fatalf("expected upgraded Plus quota, got %+v", qPlus)
		}
	})

	t.Run("POST /v1/billing/checkout validates plan and passes FRONTEND_ORIGIN return URLs", func(t *testing.T) {
		// Unknown plan -> 400
		badReq := httptest.NewRequest(http.MethodPost, "/v1/billing/checkout", bytes.NewBufferString(`{"plan":"unknown_tier"}`))
		badReq.Header.Set("Authorization", "Bearer "+token)
		badReq.Header.Set("Content-Type", "application/json")
		badResp, err := env.app.Test(badReq, -1)
		if err != nil {
			t.Fatalf("bad plan request failed: %v", err)
		}
		badResp.Body.Close()
		if badResp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for unknown plan, got %d", badResp.StatusCode)
		}

		// Default plan (empty body) -> plus_60
		okReq := httptest.NewRequest(http.MethodPost, "/v1/billing/checkout", bytes.NewBufferString(`{}`))
		okReq.Header.Set("Authorization", "Bearer "+token)
		okReq.Header.Set("Content-Type", "application/json")
		okResp, err := env.app.Test(okReq, -1)
		if err != nil {
			t.Fatalf("checkout request failed: %v", err)
		}
		defer okResp.Body.Close()
		if okResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", okResp.StatusCode)
		}

		var body map[string]string
		_ = json.NewDecoder(okResp.Body).Decode(&body)
		if body["plan"] != "plus_60" || body["session_id"] != "cs_test_plus_60_001" || !strings.HasPrefix(body["checkout_url"], "https://checkout.stripe.com/") {
			t.Fatalf("unexpected checkout response: %+v", body)
		}
		if env.checkoutCreator.lastReq.GuardianID != guardianID {
			t.Fatalf("expected GuardianID %q, got %q", guardianID, env.checkoutCreator.lastReq.GuardianID)
		}
		if env.checkoutCreator.lastReq.SuccessURL != "https://liff.scamshield.th/?checkout=success" {
			t.Fatalf("unexpected SuccessURL: %q", env.checkoutCreator.lastReq.SuccessURL)
		}
		if env.checkoutCreator.lastReq.CancelURL != "https://liff.scamshield.th/?checkout=cancel" {
			t.Fatalf("unexpected CancelURL: %q", env.checkoutCreator.lastReq.CancelURL)
		}
	})
}

func TestCORS_ExplicitOriginWithCredentialsNeverWildcard(t *testing.T) {
	t.Run("defaults to http://localhost:5173 when FrontendOrigin is empty or contains wildcard", func(t *testing.T) {
		for _, configured := range []string{"", "*", "https://liff.scamshield.th, *", "*, http://localhost:5173"} {
			fiberApp := app.NewApp(app.Config{
				JWTSecret:      testJWTSecret,
				FrontendOrigin: configured,
			})

			req := httptest.NewRequest(http.MethodOptions, "/v1/guardian/quota", nil)
			req.Header.Set("Origin", "http://localhost:5173")
			req.Header.Set("Access-Control-Request-Method", "GET")
			req.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
			resp, err := fiberApp.Test(req, -1)
			if err != nil {
				t.Fatalf("preflight failed for %q: %v", configured, err)
			}
			resp.Body.Close()

			allowOrigin := resp.Header.Get("Access-Control-Allow-Origin")
			allowCreds := resp.Header.Get("Access-Control-Allow-Credentials")
			if allowOrigin != "http://localhost:5173" {
				t.Fatalf("configured=%q: expected explicit Allow-Origin http://localhost:5173, got %q", configured, allowOrigin)
			}
			if allowOrigin == "*" {
				t.Fatalf("Allow-Origin must NEVER be wildcard *")
			}
			if allowCreds != "true" {
				t.Fatalf("expected Access-Control-Allow-Credentials=true, got %q", allowCreds)
			}
		}
	})

	t.Run("rejects untrusted origin when explicit FrontendOrigin is configured", func(t *testing.T) {
		fiberApp := app.NewApp(app.Config{
			JWTSecret:      testJWTSecret,
			FrontendOrigin: "https://liff.scamshield.th",
		})

		req := httptest.NewRequest(http.MethodOptions, "/v1/guardian/quota", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		req.Header.Set("Access-Control-Request-Method", "GET")
		resp, err := fiberApp.Test(req, -1)
		if err != nil {
			t.Fatalf("preflight failed: %v", err)
		}
		resp.Body.Close()

		if allowOrigin := resp.Header.Get("Access-Control-Allow-Origin"); allowOrigin != "" {
			t.Fatalf("expected empty Access-Control-Allow-Origin for untrusted origin, got %q", allowOrigin)
		}
	})
}

func TestOTPAuth_ConcurrentVerifySingleUseAndHTTPSCookieSecure(t *testing.T) {
	env := newAuthQuotaBillingEnv("https://liff.scamshield.th")

	phone := "0819990000"
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"`+phone+`"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.app.Test(req, -1)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("request OTP failed: err=%v resp=%v", err, resp)
	}
	resp.Body.Close()

	realOTP := env.otpSender.codeFor("+66819990000")

	// Launch 8 concurrent verify requests with the same valid single-use OTP
	const workers = 8
	statuses := make(chan int, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			vReq := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify",
				bytes.NewBufferString(`{"phone":"`+phone+`","otp":"`+realOTP+`"}`))
			vReq.Header.Set("Content-Type", "application/json")
			vReq.Header.Set("X-Forwarded-Proto", "https")
			vResp, err := env.app.Test(vReq, -1)
			if err != nil {
				statuses <- 0
				return
			}
			defer vResp.Body.Close()
			if vResp.StatusCode == http.StatusOK {
				var foundSecure bool
				for _, ck := range vResp.Cookies() {
					if ck.Name == middleware.CookieTokenName && ck.Secure {
						foundSecure = true
					}
				}
				if !foundSecure {
					t.Errorf("expected Secure flag on %s cookie over HTTPS", middleware.CookieTokenName)
				}
			}
			statuses <- vResp.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)

	okCount := 0
	unauthCount := 0
	for code := range statuses {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusUnauthorized:
			unauthCount++
		default:
			t.Fatalf("unexpected status code during concurrent verify: %d", code)
		}
	}
	if okCount != 1 || unauthCount != workers-1 {
		t.Fatalf("expected exactly 1 success and %d unauthorized, got ok=%d unauth=%d", workers-1, okCount, unauthCount)
	}
}
