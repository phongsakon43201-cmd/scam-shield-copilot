package app_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

type sipTestEnv struct {
	phoneRepo  *repository.MemoryPhoneBindingRepository
	callerCache *repository.MemoryCallerIDCache
	quotaRepo  *repository.MemoryFairUseQuotaRepository
	callRepo   *repository.MemoryScreenedCallRepository
	alertQueue *repository.MemoryAlertQueue
	app        interface {
		Test(req *http.Request, msTimeout ...int) (*http.Response, error)
	}
}

func newSIPTestEnv() *sipTestEnv {
	phoneRepo := repository.NewMemoryPhoneBindingRepository()
	callerCache := repository.NewMemoryCallerIDCache()
	quotaRepo := repository.NewMemoryFairUseQuotaRepository()
	callRepo := repository.NewMemoryScreenedCallRepository()
	alertQueue := repository.NewMemoryAlertQueue()

	fiberApp := app.NewApp(app.Config{
		JWTSecret:   testJWTSecret,
		PhoneRepo:   phoneRepo,
		CallerCache: callerCache,
		QuotaRepo:   quotaRepo,
		CallRepo:    callRepo,
		AlertQueue:  alertQueue,
	})

	return &sipTestEnv{
		phoneRepo:   phoneRepo,
		callerCache: callerCache,
		quotaRepo:   quotaRepo,
		callRepo:    callRepo,
		alertQueue:  alertQueue,
		app:         fiberApp,
	}
}

func TestSIPInbound_RejectsUnregisteredCallerID(t *testing.T) {
	env := newSIPTestEnv()

	payload := `{"caller_id":"0899990000"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/sip/inbound", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")

	resp, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatalf("SIP inbound failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for unregistered caller, got %d", resp.StatusCode)
	}

	var body struct {
		Status        string `json:"status"`
		Reason        string `json:"reason"`
		BilledSeconds int    `json:"billed_seconds"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if body.Status != string(domain.CallStatusRejected) {
		t.Fatalf("expected REJECTED, got %q", body.Status)
	}
	if body.BilledSeconds != 0 {
		t.Fatalf("expected 0 billed seconds, got %d", body.BilledSeconds)
	}
}

func TestSIPInboundAndFairUseQuota_SoftCapGraceAndAlerts(t *testing.T) {
	env := newSIPTestEnv()
	token := mustSignToken(t, "guardian-quota", time.Hour)

	// 1. Register ProtectedSenior phone via HTTP
	regReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones", bytes.NewBufferString(`{"phone_number":"0812345678","senior_name":"คุณแม่"}`))
	regReq.Header.Set("Authorization", "Bearer "+token)
	regReq.Header.Set("Content-Type", "application/json")
	regResp, err := env.app.Test(regReq, -1)
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("failed to register senior phone: err=%v status=%v", err, regResp)
	}
	regResp.Body.Close()

	// 2. Inbound SIP call with local Thai format -> admitted as ACTIVE
	inReq := httptest.NewRequest(http.MethodPost, "/v1/sip/inbound", bytes.NewBufferString(`{"caller_id":"0812345678"}`))
	inReq.Header.Set("Content-Type", "application/json")
	inResp, err := env.app.Test(inReq, -1)
	if err != nil {
		t.Fatalf("SIP inbound failed: %v", err)
	}
	defer inResp.Body.Close()
	if inResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for registered caller, got %d", inResp.StatusCode)
	}

	var admitted struct {
		CallID          string `json:"call_id"`
		GuardianID      string `json:"guardian_id"`
		CallerID        string `json:"caller_id"`
		Status          string `json:"status"`
		QuotaLimitSec   int    `json:"quota_limit_seconds"`
		QuotaUsedSec    int    `json:"quota_used_seconds"`
	}
	if err := json.NewDecoder(inResp.Body).Decode(&admitted); err != nil {
		t.Fatalf("decode inbound response failed: %v", err)
	}
	if admitted.Status != string(domain.CallStatusActive) || admitted.GuardianID != "guardian-quota" || admitted.CallerID != "+66812345678" {
		t.Fatalf("unexpected admitted call: %+v", admitted)
	}
	if admitted.QuotaLimitSec != 1500 {
		t.Fatalf("expected 1500s fair use quota, got %d", admitted.QuotaLimitSec)
	}

	// 3. Record 1200s (80%) mid-call -> still ACTIVE, emits 80% LINE alert ONCE
	tick := func(callID string, deltaSec int) (int, map[string]any) {
		body := map[string]any{"call_id": callID, "delta_seconds": deltaSec}
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/v1/sip/usage", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("SIP usage tick failed: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	status80, body80 := tick(admitted.CallID, 1200)
	if status80 != http.StatusOK || body80["status"] != string(domain.CallStatusActive) {
		t.Fatalf("expected 200 ACTIVE at 1200s, got %d %+v", status80, body80)
	}
	alerts := env.alertQueue.Messages()
	if len(alerts) != 1 || alerts[0].Type != domain.AlertTypeQuota80 {
		t.Fatalf("expected exactly 1 QUOTA_80_PERCENT alert, got %+v", alerts)
	}

	// 4. Record +350s (total 1550s, crosses 1500s mid-call) -> transitions to GRACE (not cut off!), emits 100% alert with UpgradeCTA
	status100, body100 := tick(admitted.CallID, 350)
	if status100 != http.StatusOK || body100["status"] != string(domain.CallStatusGrace) {
		t.Fatalf("expected 200 GRACE at 1550s, got %d %+v", status100, body100)
	}
	alerts = env.alertQueue.Messages()
	if len(alerts) != 2 || alerts[1].Type != domain.AlertTypeQuota100 || alerts[1].UpgradeCTA == "" {
		t.Fatalf("expected 2nd alert to be QUOTA_100_PERCENT with UpgradeCTA, got %+v", alerts)
	}

	// 5. Record +250s more in GRACE (total grace = 300s cap) -> transitions to ENDED; no duplicate 80%/100% alerts
	statusEnd, bodyEnd := tick(admitted.CallID, 250)
	if statusEnd != http.StatusOK || bodyEnd["status"] != string(domain.CallStatusEnded) {
		t.Fatalf("expected 200 ENDED after +300s grace finish, got %d %+v", statusEnd, bodyEnd)
	}
	if len(env.alertQueue.Messages()) != 2 {
		t.Fatalf("expected no duplicate quota alerts, got %d", len(env.alertQueue.Messages()))
	}

	// 6. New inbound SIP call for exhausted household (quotaUsedSec >= 1500) -> REJECTED immediately with 0s billed
	inReq2 := httptest.NewRequest(http.MethodPost, "/v1/sip/inbound", bytes.NewBufferString(`{"caller_id":"+66812345678"}`))
	inReq2.Header.Set("Content-Type", "application/json")
	inResp2, err := env.app.Test(inReq2, -1)
	if err != nil {
		t.Fatalf("second SIP inbound failed: %v", err)
	}
	defer inResp2.Body.Close()
	if inResp2.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("expected 402 Payment Required for exhausted household, got %d", inResp2.StatusCode)
	}
	var rej2 struct {
		Status        string `json:"status"`
		BilledSeconds int    `json:"billed_seconds"`
	}
	_ = json.NewDecoder(inResp2.Body).Decode(&rej2)
	if rej2.Status != string(domain.CallStatusRejected) || rej2.BilledSeconds != 0 {
		t.Fatalf("expected REJECTED with 0 billed seconds, got %+v", rej2)
	}
}

func TestSIPHangup_EndsActiveCallAndBillsSeconds(t *testing.T) {
	env := newSIPTestEnv()
	token := mustSignToken(t, "guardian-hangup", time.Hour)

	regReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones", bytes.NewBufferString(`{"phone_number":"0823456789","senior_name":"คุณพ่อ"}`))
	regReq.Header.Set("Authorization", "Bearer "+token)
	regReq.Header.Set("Content-Type", "application/json")
	regResp, _ := env.app.Test(regReq, -1)
	regResp.Body.Close()

	inReq := httptest.NewRequest(http.MethodPost, "/v1/sip/inbound", bytes.NewBufferString(`{"caller_id":"0823456789"}`))
	inReq.Header.Set("Content-Type", "application/json")
	inResp, _ := env.app.Test(inReq, -1)
	var admitted struct {
		CallID string `json:"call_id"`
	}
	_ = json.NewDecoder(inResp.Body).Decode(&admitted)
	inResp.Body.Close()

	hangupBody, _ := json.Marshal(map[string]any{
		"call_id":          admitted.CallID,
		"duration_seconds": 180,
	})
	hReq := httptest.NewRequest(http.MethodPost, "/v1/sip/hangup", bytes.NewReader(hangupBody))
	hReq.Header.Set("Content-Type", "application/json")
	hResp, err := env.app.Test(hReq, -1)
	if err != nil {
		t.Fatalf("hangup failed: %v", err)
	}
	defer hResp.Body.Close()

	if hResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on hangup, got %d", hResp.StatusCode)
	}
	var out struct {
		Status          string `json:"status"`
		DurationSeconds int    `json:"duration_seconds"`
		QuotaUsedSec    int    `json:"quota_used_seconds"`
	}
	_ = json.NewDecoder(hResp.Body).Decode(&out)
	if out.Status != string(domain.CallStatusEnded) || out.DurationSeconds != 180 || out.QuotaUsedSec != 180 {
		t.Fatalf("unexpected hangup result: %+v", out)
	}
}
