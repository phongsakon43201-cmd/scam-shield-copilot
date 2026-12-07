package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/repository"
)

type riskTestEnv struct {
	phoneRepo     *repository.MemoryPhoneBindingRepository
	callerCache   *repository.MemoryCallerIDCache
	quotaRepo     *repository.MemoryFairUseQuotaRepository
	callRepo      *repository.MemoryScreenedCallRepository
	alertQueue    *repository.MemoryAlertQueue
	voiceRepo     *repository.MemoryVoiceProfileRepository
	voiceCache    *repository.MemoryVoiceProfileCache
	storage       *repository.MemoryObjectStorage
	cooldownStore *repository.MemoryCooldownStore
	sseBroker     *sse.Broker
	clockMu       sync.Mutex
	now           time.Time
	app           interface {
		Test(req *http.Request, msTimeout ...int) (*http.Response, error)
	}
}

func newRiskTestEnv() *riskTestEnv {
	env := &riskTestEnv{
		phoneRepo:   repository.NewMemoryPhoneBindingRepository(),
		callerCache: repository.NewMemoryCallerIDCache(),
		quotaRepo:   repository.NewMemoryFairUseQuotaRepository(),
		callRepo:    repository.NewMemoryScreenedCallRepository(),
		alertQueue:  repository.NewMemoryAlertQueue(),
		voiceRepo:   repository.NewMemoryVoiceProfileRepository(),
		voiceCache:  repository.NewMemoryVoiceProfileCache(),
		storage:     repository.NewMemoryObjectStorage(),
		sseBroker:   sse.NewBroker(),
		now:         time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
	}

	nowFn := func() time.Time {
		env.clockMu.Lock()
		defer env.clockMu.Unlock()
		return env.now
	}
	env.cooldownStore = repository.NewMemoryCooldownStore(nowFn)

	env.app = app.NewApp(app.Config{
		JWTSecret:         testJWTSecret,
		PhoneRepo:         env.phoneRepo,
		CallerCache:       env.callerCache,
		QuotaRepo:         env.quotaRepo,
		CallRepo:          env.callRepo,
		AlertQueue:        env.alertQueue,
		VoiceProfileRepo:  env.voiceRepo,
		VoiceProfileCache: env.voiceCache,
		ObjectStorage:     env.storage,
		AISynthesizer:     repository.NewStubAISynthesizer(nil),
		AIScorer:          repository.NewStubAIScorer(),
		CooldownStore:     env.cooldownStore,
		SSEBroker:         env.sseBroker,
	})
	return env
}

func (e *riskTestEnv) advanceClock(d time.Duration) {
	e.clockMu.Lock()
	e.now = e.now.Add(d)
	e.clockMu.Unlock()
}

func (e *riskTestEnv) setupActiveCall(t *testing.T, guardianID, phone string) (string, string) {
	t.Helper()
	token := mustSignToken(t, guardianID, time.Hour)

	// Register ProtectedSenior phone
	regReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/seniors/phones",
		bytes.NewBufferString(`{"phone_number":"`+phone+`","senior_name":"คุณแม่"}`))
	regReq.Header.Set("Authorization", "Bearer "+token)
	regReq.Header.Set("Content-Type", "application/json")
	regResp, err := e.app.Test(regReq, -1)
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register phone failed: err=%v resp=%v", err, regResp)
	}
	regResp.Body.Close()

	// Create VoiceProfile so HIGH/CRITICAL returns voice_profile_audio_key
	sampleB64 := base64.StdEncoding.EncodeToString([]byte("fake-30s-sample"))
	vpBody, _ := json.Marshal(map[string]any{
		"consent_granted":     true,
		"sample_audio_base64": sampleB64,
	})
	vpReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/voice-profile", bytes.NewReader(vpBody))
	vpReq.Header.Set("Authorization", "Bearer "+token)
	vpReq.Header.Set("Content-Type", "application/json")
	vpResp, err := e.app.Test(vpReq, -1)
	if err != nil || vpResp.StatusCode != http.StatusCreated {
		t.Fatalf("create voice profile failed: err=%v resp=%v", err, vpResp)
	}
	vpResp.Body.Close()

	// Start inbound SIP call
	inReq := httptest.NewRequest(http.MethodPost, "/v1/sip/inbound",
		bytes.NewBufferString(`{"caller_id":"`+phone+`"}`))
	inReq.Header.Set("Content-Type", "application/json")
	inResp, err := e.app.Test(inReq, -1)
	if err != nil || inResp.StatusCode != http.StatusOK {
		t.Fatalf("inbound call failed: err=%v resp=%v", err, inResp)
	}
	var admitted struct {
		CallID string `json:"call_id"`
	}
	_ = json.NewDecoder(inResp.Body).Decode(&admitted)
	inResp.Body.Close()

	return token, admitted.CallID
}

func TestRiskStateMachine_MediumHighCriticalCooldownPIIMaskingAndSSE(t *testing.T) {
	env := newRiskTestEnv()
	tokenA, callID := env.setupActiveCall(t, "guardian-risk-a", "0819001122")
	tokenB := mustSignToken(t, "guardian-risk-b", time.Hour)

	// Record S3 put count before utterances (zero raw call audio may be written to S3 during utterances!)
	s3PutsBefore := len(env.storage.PutKeys())

	// Start SSE stream for Guardian A (expecting 3 events: MEDIUM, HIGH, CRITICAL)
	var sseEvents []domain.SSEAlertEvent
	var sseErr error
	var sseWG sync.WaitGroup
	sseWG.Add(1)
	go func() {
		defer sseWG.Done()
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/alerts/stream?max_events=3", nil)
		req.Header.Set("Authorization", "Bearer "+tokenA)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			sseErr = err
			return
		}
		defer resp.Body.Close()

		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
			t.Errorf("expected text/event-stream, got %q", ct)
			return
		}

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				var evt domain.SSEAlertEvent
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &evt); err == nil {
					sseEvents = append(sseEvents, evt)
				}
			}
		}
	}()

	// Verify Guardian B cannot connect to Guardian A's SSE stream (anti-IDOR)
	idorReq := httptest.NewRequest(http.MethodGet, "/v1/guardian/alerts/stream?guardian_id=guardian-risk-a", nil)
	idorReq.Header.Set("Authorization", "Bearer "+tokenB)
	idorResp, err := env.app.Test(idorReq, -1)
	if err != nil {
		t.Fatalf("IDOR SSE request failed: %v", err)
	}
	idorResp.Body.Close()
	if idorResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-household SSE stream, got %d", idorResp.StatusCode)
	}

	// Wait deterministically until Guardian A's SSE subscriber is registered
	deadline := time.Now().Add(2 * time.Second)
	for env.sseBroker.SubscriberCount("guardian-risk-a") == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for SSE subscriber registration")
		}
		time.Sleep(5 * time.Millisecond)
	}

	postUtterance := func(utterance string, durationSec int) map[string]any {
		body, _ := json.Marshal(map[string]any{
			"call_id":      callID,
			"utterance":    utterance,
			"duration_sec": durationSec,
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/sip/utterance", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("POST utterance failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK for utterance, got %d", resp.StatusCode)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}

	// 1. LOW utterance -> no SSE, no SQS, no audio injection
	lowRes := postUtterance("สวัสดีครับ โทรจากโรงพยาบาลนัดตรวจสุขภาพครับ", 10)
	if lowRes["risk_tier"] != string(domain.RiskTierLow) || lowRes["inject_audio"] != false {
		t.Fatalf("expected LOW with inject_audio=false, got %+v", lowRes)
	}
	if len(env.alertQueue.Messages()) != 0 {
		t.Fatalf("expected 0 SQS alerts on LOW, got %d", len(env.alertQueue.Messages()))
	}

	// 2. MEDIUM utterance with PII (phone + 13-digit Thai ID) -> SSE warning ONLY, no audio injection, no SQS
	medRes := postUtterance("จากเจ้าหน้าที่ตำรวจ บัญชีของคุณเกี่ยวข้องคดี โทรกลับ 081-234-5678 บัตร 1-2345-67890-12-3", 10)
	if medRes["risk_tier"] != string(domain.RiskTierMedium) || medRes["inject_audio"] != false {
		t.Fatalf("expected MEDIUM with inject_audio=false, got %+v", medRes)
	}
	if len(env.alertQueue.Messages()) != 0 {
		t.Fatalf("expected 0 SQS alerts on MEDIUM, got %d", len(env.alertQueue.Messages()))
	}

	// 3. HIGH utterance -> inject_audio=true + voice_profile_audio_key + arms 30s cooldown + SSE + SQS LINE Push
	highRes := postUtterance("ต้องโอนเงินไปตรวจสอบบัญชีปลอดภัยทันที ห้ามบอกลูกหลานเด็ดขาด", 10)
	if highRes["risk_tier"] != string(domain.RiskTierHigh) && highRes["risk_tier"] != string(domain.RiskTierCritical) {
		t.Fatalf("expected HIGH or CRITICAL, got %+v", highRes)
	}
	if highRes["inject_audio"] != true {
		t.Fatalf("expected inject_audio=true when cooldown inactive, got %+v", highRes)
	}
	if highRes["voice_profile_audio_key"] == "" {
		t.Fatalf("expected voice_profile_audio_key to be returned, got %+v", highRes)
	}
	if len(env.alertQueue.Messages()) != 1 {
		t.Fatalf("expected 1 SQS LINE alert on HIGH, got %d", len(env.alertQueue.Messages()))
	}

	// 4. Another HIGH/CRITICAL utterance 10s later (cooldown active!) -> inject_audio=false, cooldown_remaining_sec > 0
	env.advanceClock(10 * time.Second)
	coolRes := postUtterance("รีบโอนเงินเดี๋ยวนี้ไม่งั้นจะออกหมายจับ", 10)
	if coolRes["inject_audio"] != false {
		t.Fatalf("expected inject_audio=false while 30s cooldown active, got %+v", coolRes)
	}
	if rem, ok := coolRes["cooldown_remaining_sec"].(float64); !ok || rem <= 0 {
		t.Fatalf("expected cooldown_remaining_sec > 0, got %+v", coolRes["cooldown_remaining_sec"])
	}

	sseWG.Wait()
	if sseErr != nil {
		t.Fatalf("SSE stream error: %v", sseErr)
	}
	if len(sseEvents) != 3 {
		t.Fatalf("expected 3 SSE events (MEDIUM + HIGH + CRITICAL), got %d: %+v", len(sseEvents), sseEvents)
	}

	// 5. Advance clock +25s (total 35s > 30s cooldown) -> next CRITICAL utterance injects audio again!
	env.advanceClock(25 * time.Second)
	afterCoolRes := postUtterance("โอนเงินเข้าบัญชีตรวจสอบทันที", 10)
	if afterCoolRes["inject_audio"] != true {
		t.Fatalf("expected inject_audio=true after 30s cooldown expired, got %+v", afterCoolRes)
	}

	// 6. Verify PII masking in stored ScreenedCall transcripts AND zero raw call audio written to S3
	storedCall, err := env.callRepo.GetByID(context.Background(), callID)
	if err != nil {
		t.Fatalf("failed to load call: %v", err)
	}
	joined := strings.Join(storedCall.MaskedTranscripts, " ")
	if strings.Contains(joined, "081-234-5678") || strings.Contains(joined, "1-2345-67890-12-3") {
		t.Fatalf("stored transcripts must mask phone numbers and 13-digit Thai IDs, got: %q", joined)
	}
	if storedCall.DurationSeconds != 50 {
		t.Fatalf("expected 50s billed via SIPQuotaService across 5 utterances, got %d", storedCall.DurationSeconds)
	}
	if len(env.storage.PutKeys()) != s3PutsBefore {
		t.Fatalf("expected ZERO raw call audio persisted to S3 during utterances")
	}
}
