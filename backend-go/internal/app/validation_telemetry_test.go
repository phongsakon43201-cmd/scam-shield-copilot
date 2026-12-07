package app_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

func TestValidationTelemetry_FeedbackAntiIDORAndSummaryKPIs(t *testing.T) {
	phoneRepo := repository.NewMemoryPhoneBindingRepository()
	callerCache := repository.NewMemoryCallerIDCache()
	quotaRepo := repository.NewMemoryFairUseQuotaRepository()
	callRepo := repository.NewMemoryScreenedCallRepository()
	alertQueue := repository.NewMemoryAlertQueue()
	stripeEventRepo := repository.NewMemoryStripeEventRepository()
	guardianRepo := repository.NewMemoryGuardianRepository()

	fiberApp := app.NewApp(app.Config{
		JWTSecret:           testJWTSecret,
		StripeWebhookSecret: testStripeWebhookSecret,
		PhoneRepo:           phoneRepo,
		CallerCache:         callerCache,
		QuotaRepo:           quotaRepo,
		CallRepo:            callRepo,
		AlertQueue:          alertQueue,
		StripeEventRepo:     stripeEventRepo,
		GuardianRepo:        guardianRepo,
	})

	tokenA := mustSignToken(t, "guardian-val-a", time.Hour)
	tokenB := mustSignToken(t, "guardian-val-b", time.Hour)

	// 1. Register 2 households (A and B)
	for _, tc := range []struct {
		tok   string
		phone string
	}{
		{tokenA, "0815551111"},
		{tokenB, "0815552222"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones",
			bytes.NewBufferString(`{"phone_number":"`+tc.phone+`","senior_name":"คุณแม่"}`))
		req.Header.Set("Authorization", "Bearer "+tc.tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := fiberApp.Test(req, -1)
		if err != nil || resp.StatusCode != http.StatusCreated {
			t.Fatalf("register phone failed: err=%v resp=%v", err, resp)
		}
		resp.Body.Close()
	}

	// 2. Household A starts a ScreenedCall and receives HIGH/CRITICAL scam utterance
	inReq := httptest.NewRequest(http.MethodPost, "/v1/sip/inbound", bytes.NewBufferString(`{"caller_id":"0815551111"}`))
	inReq.Header.Set("Content-Type", "application/json")
	inResp, _ := fiberApp.Test(inReq, -1)
	var admitted struct {
		CallID string `json:"call_id"`
	}
	_ = json.NewDecoder(inResp.Body).Decode(&admitted)
	inResp.Body.Close()

	uttBody, _ := json.Marshal(map[string]any{
		"call_id":      admitted.CallID,
		"utterance":    "ต้องโอนเงินไปตรวจสอบบัญชีปลอดภัยทันที ห้ามบอกลูกหลาน บัตร 1-2345-67890-12-3",
		"duration_sec": 15,
	})
	uttReq := httptest.NewRequest(http.MethodPost, "/v1/sip/utterance", bytes.NewReader(uttBody))
	uttReq.Header.Set("Content-Type", "application/json")
	uttResp, err := fiberApp.Test(uttReq, -1)
	if err != nil || uttResp.StatusCode != http.StatusOK {
		t.Fatalf("utterance failed: err=%v resp=%v", err, uttResp)
	}
	uttResp.Body.Close()

	// 3. Anti-IDOR: Guardian B cannot submit feedback for Guardian A's call -> 403 Forbidden
	fbBody := `{"ended_by_senior_hangup":true,"false_positive":false}`
	idorReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/calls/"+admitted.CallID+"/feedback", bytes.NewBufferString(fbBody))
	idorReq.Header.Set("Authorization", "Bearer "+tokenB)
	idorReq.Header.Set("Content-Type", "application/json")
	idorResp, err := fiberApp.Test(idorReq, -1)
	if err != nil {
		t.Fatalf("IDOR feedback request failed: %v", err)
	}
	idorResp.Body.Close()
	if idorResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-household feedback, got %d", idorResp.StatusCode)
	}

	// 4. Guardian A submits feedback -> 200 OK
	fbReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/calls/"+admitted.CallID+"/feedback", bytes.NewBufferString(fbBody))
	fbReq.Header.Set("Authorization", "Bearer "+tokenA)
	fbReq.Header.Set("Content-Type", "application/json")
	fbResp, err := fiberApp.Test(fbReq, -1)
	if err != nil {
		t.Fatalf("feedback request failed: %v", err)
	}
	fbResp.Body.Close()
	if fbResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for owner feedback, got %d", fbResp.StatusCode)
	}

	// 5. Household A converts via Stripe webhook (RealPaidConverted = true -> 1/2 = 0.5 WTP rate)
	stripePayload, _ := json.Marshal(map[string]any{
		"id":   "evt_val_paid_1",
		"type": "checkout.session.completed",
		"data": map[string]any{
			"object": map[string]any{
				"metadata": map[string]any{
					"guardian_id": "guardian-val-a",
					"plan":        "plus_60",
				},
			},
		},
	})
	sig := service.SignStripeWebhookPayload(stripePayload, testStripeWebhookSecret, time.Now().Unix())
	whReq := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(stripePayload))
	whReq.Header.Set("Content-Type", "application/json")
	whReq.Header.Set("Stripe-Signature", sig)
	whResp, err := fiberApp.Test(whReq, -1)
	if err != nil || whResp.StatusCode != http.StatusOK {
		t.Fatalf("stripe webhook failed: err=%v resp=%v", err, whResp)
	}
	whResp.Body.Close()

	// 6. Unauthenticated GET /v1/validation/summary -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/v1/validation/summary", nil)
	unauthResp, _ := fiberApp.Test(unauthReq, -1)
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated validation summary, got %d", unauthResp.StatusCode)
	}

	// 7. Authenticated GET /v1/validation/summary -> 200 OK with KPIs and ZERO PII
	sumReq := httptest.NewRequest(http.MethodGet, "/v1/validation/summary", nil)
	sumReq.Header.Set("Authorization", "Bearer "+tokenA)
	sumResp, err := fiberApp.Test(sumReq, -1)
	if err != nil {
		t.Fatalf("validation summary failed: %v", err)
	}
	defer sumResp.Body.Close()
	if sumResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", sumResp.StatusCode)
	}

	var rawBuf bytes.Buffer
	_, _ = rawBuf.ReadFrom(sumResp.Body)
	rawJSON := rawBuf.String()

	// Zero raw PII / phone numbers / Thai IDs in summary response
	for _, forbidden := range []string{"0815551111", "+66815551111", "0815552222", "1-2345-67890-12-3"} {
		if strings.Contains(rawJSON, forbidden) {
			t.Fatalf("validation summary must NOT contain raw PII %q, got: %s", forbidden, rawJSON)
		}
	}

	var summary struct {
		TotalHouseholds    int     `json:"total_households"`
		TotalScreenedCalls int     `json:"total_screened_calls"`
		ActivationRate     float64 `json:"activation_rate"`
		P95LatencyMs       int64   `json:"p95_latency_ms"`
		HighRiskHangupRate float64 `json:"high_risk_hangup_rate"`
		FalsePositiveRate  float64 `json:"false_positive_rate"`
		RealPaidWTPRate    float64 `json:"real_paid_wtp_rate"`
	}
	if err := json.Unmarshal(rawBuf.Bytes(), &summary); err != nil {
		t.Fatalf("decode summary failed: %v", err)
	}

	if summary.TotalHouseholds != 2 {
		t.Fatalf("expected 2 households, got %d", summary.TotalHouseholds)
	}
	if summary.TotalScreenedCalls != 1 {
		t.Fatalf("expected 1 screened call, got %d", summary.TotalScreenedCalls)
	}
	if summary.ActivationRate != 0.5 {
		t.Fatalf("expected activation_rate 0.5, got %v", summary.ActivationRate)
	}
	if summary.HighRiskHangupRate != 1.0 {
		t.Fatalf("expected high_risk_hangup_rate 1.0, got %v", summary.HighRiskHangupRate)
	}
	if summary.FalsePositiveRate != 0.0 {
		t.Fatalf("expected false_positive_rate 0.0, got %v", summary.FalsePositiveRate)
	}
	if summary.RealPaidWTPRate != 0.5 {
		t.Fatalf("expected real_paid_wtp_rate 0.5, got %v", summary.RealPaidWTPRate)
	}
	if summary.P95LatencyMs > 3000 {
		t.Fatalf("expected p95_latency_ms <= 3000, got %d", summary.P95LatencyMs)
	}
}
