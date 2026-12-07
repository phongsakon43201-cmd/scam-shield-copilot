package app_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
)

type voiceTestEnv struct {
	voiceRepo  *repository.MemoryVoiceProfileRepository
	voiceCache *repository.MemoryVoiceProfileCache
	storage    *repository.MemoryObjectStorage
	synth      *repository.StubAISynthesizer
	app        interface {
		Test(req *http.Request, msTimeout ...int) (*http.Response, error)
	}
}

func newVoiceTestEnv(synthErr error) *voiceTestEnv {
	voiceRepo := repository.NewMemoryVoiceProfileRepository()
	voiceCache := repository.NewMemoryVoiceProfileCache()
	storage := repository.NewMemoryObjectStorage()
	synth := repository.NewStubAISynthesizer(synthErr)

	fiberApp := app.NewApp(app.Config{
		JWTSecret:         testJWTSecret,
		VoiceProfileRepo:  voiceRepo,
		VoiceProfileCache: voiceCache,
		ObjectStorage:     storage,
		AISynthesizer:     synth,
	})

	return &voiceTestEnv{
		voiceRepo:  voiceRepo,
		voiceCache: voiceCache,
		storage:    storage,
		synth:      synth,
		app:        fiberApp,
	}
}

func TestVoiceProfile_PDPA26ConsentRequired(t *testing.T) {
	env := newVoiceTestEnv(nil)
	token := mustSignToken(t, "guardian-pdpa", time.Hour)

	sampleB64 := base64.StdEncoding.EncodeToString([]byte("fake-30s-wav-bytes"))
	payload, _ := json.Marshal(map[string]any{
		"consent_granted":     false,
		"sample_audio_base64": sampleB64,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/guardian/voice-profile", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatalf("POST voice-profile failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 Unprocessable Entity when PDPA 26 consent is false, got %d", resp.StatusCode)
	}
	if len(env.storage.PutKeys()) != 0 {
		t.Fatalf("expected zero S3 uploads when consent is missing, got %v", env.storage.PutKeys())
	}
}

func TestVoiceProfile_SynthesizesAndDeletesRawSampleImmediatelyOnSuccess(t *testing.T) {
	env := newVoiceTestEnv(nil)
	token := mustSignToken(t, "guardian-voice-ok", time.Hour)

	sampleB64 := base64.StdEncoding.EncodeToString([]byte("fake-30s-wav-bytes"))
	payload, _ := json.Marshal(map[string]any{
		"consent_granted":     true,
		"sample_audio_base64": sampleB64,
		"warning_text":        "แม่ครับ วางสายก่อนนะครับ น่าจะเป็นมิจฉาชีพ",
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/guardian/voice-profile", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatalf("POST voice-profile failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
	}

	var created struct {
		GuardianID    string `json:"guardian_id"`
		ConsentPDPA26 bool   `json:"consent_pdpa_26"`
		WarningMP3Key string `json:"warning_mp3_key"`
		Status        string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if !created.ConsentPDPA26 || created.WarningMP3Key == "" || created.Status != "READY" {
		t.Fatalf("unexpected voice profile response: %+v", created)
	}

	// Verify transient raw 30s sample was uploaded AND immediately deleted from S3
	var foundTransientPut bool
	for _, k := range env.storage.PutKeys() {
		if strings.HasPrefix(k, "transient-samples/") {
			foundTransientPut = true
			exists, _ := env.storage.Exists(context.Background(), k)
			if exists {
				t.Fatalf("raw 30s sample %q MUST be deleted from S3 immediately after synthesis", k)
			}
		}
	}
	if !foundTransientPut {
		t.Fatalf("expected transient 30s sample upload to S3 before synthesis")
	}

	// Verify synthesized warning .mp3 remains stored in S3 and cached
	mp3Exists, _ := env.storage.Exists(context.Background(), created.WarningMP3Key)
	if !mp3Exists {
		t.Fatalf("expected synthesized .mp3 %q to exist in S3", created.WarningMP3Key)
	}
	cachedKey, found, _ := env.voiceCache.GetWarningMP3Key(context.Background(), "guardian-voice-ok")
	if !found || cachedKey != created.WarningMP3Key {
		t.Fatalf("expected cache hit for voice profile mp3 key, got found=%v key=%q", found, cachedKey)
	}
}

func TestVoiceProfile_DeletesRawSampleImmediatelyOnSynthesisError(t *testing.T) {
	env := newVoiceTestEnv(errors.New("fastapi synthesis timeout"))
	token := mustSignToken(t, "guardian-voice-err", time.Hour)

	sampleB64 := base64.StdEncoding.EncodeToString([]byte("fake-30s-wav-bytes"))
	payload, _ := json.Marshal(map[string]any{
		"consent_granted":     true,
		"sample_audio_base64": sampleB64,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/guardian/voice-profile", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatalf("POST voice-profile failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502 Bad Gateway on synthesis error, got %d", resp.StatusCode)
	}

	// Verify transient raw 30s sample was STILL deleted immediately via defer
	if len(env.storage.PutKeys()) == 0 {
		t.Fatalf("expected transient sample upload before synthesis failure")
	}
	for _, k := range env.storage.PutKeys() {
		exists, _ := env.storage.Exists(context.Background(), k)
		if exists {
			t.Fatalf("raw 30s sample %q MUST be deleted from S3 even when synthesis fails", k)
		}
	}
}

func TestVoiceProfile_RightToErasureAndAntiIDOR(t *testing.T) {
	env := newVoiceTestEnv(nil)
	tokenA := mustSignToken(t, "guardian-a", time.Hour)
	tokenB := mustSignToken(t, "guardian-b", time.Hour)

	// Create voice profile for Guardian A
	sampleB64 := base64.StdEncoding.EncodeToString([]byte("fake-30s-wav-bytes"))
	payload, _ := json.Marshal(map[string]any{
		"consent_granted":     true,
		"sample_audio_base64": sampleB64,
	})
	createReq := httptest.NewRequest(http.MethodPost, "/v1/guardian/voice-profile", bytes.NewReader(payload))
	createReq.Header.Set("Authorization", "Bearer "+tokenA)
	createReq.Header.Set("Content-Type", "application/json")
	createResp, err := env.app.Test(createReq, -1)
	if err != nil || createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create voice profile failed: err=%v resp=%v", err, createResp)
	}
	var created struct {
		WarningMP3Key string `json:"warning_mp3_key"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()

	// Anti-IDOR: Guardian B attempting to delete Guardian A's voice profile via X-Guardian-ID header -> 403
	idorReq := httptest.NewRequest(http.MethodDelete, "/v1/guardian/voice-profile", nil)
	idorReq.Header.Set("Authorization", "Bearer "+tokenB)
	idorReq.Header.Set("X-Guardian-ID", "guardian-a")
	idorResp, err := env.app.Test(idorReq, -1)
	if err != nil {
		t.Fatalf("IDOR delete request failed: %v", err)
	}
	idorResp.Body.Close()
	if idorResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-household erasure, got %d", idorResp.StatusCode)
	}

	// Guardian A executes Right to Erasure -> 200 OK, metadata + cache + S3 .mp3 permanently deleted
	delReq := httptest.NewRequest(http.MethodDelete, "/v1/guardian/voice-profile", nil)
	delReq.Header.Set("Authorization", "Bearer "+tokenA)
	delResp, err := env.app.Test(delReq, -1)
	if err != nil {
		t.Fatalf("DELETE voice-profile failed: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for Right to Erasure, got %d", delResp.StatusCode)
	}

	if _, err := env.voiceRepo.GetByGuardian(context.Background(), "guardian-a"); err == nil {
		t.Fatalf("expected voice profile metadata to be permanently deleted")
	}
	if _, found, _ := env.voiceCache.GetWarningMP3Key(context.Background(), "guardian-a"); found {
		t.Fatalf("expected voice profile cache entry to be deleted")
	}
	if exists, _ := env.storage.Exists(context.Background(), created.WarningMP3Key); exists {
		t.Fatalf("expected synthesized .mp3 %q to be deleted from S3", created.WarningMP3Key)
	}
}
