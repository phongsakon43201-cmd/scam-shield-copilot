package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/repository"
)

type sseEventContract struct {
	Version        string   `json:"version"`
	StreamEndpoint string   `json:"stream_endpoint"`
	Events         []string `json:"events"`
}

// fixedStepScorer returns a deterministic +30 risk delta per utterance so
// consecutive utterances deterministically traverse MEDIUM (30) -> HIGH (60) -> CRITICAL (90).
type fixedStepScorer struct{}

func (fixedStepScorer) ScoreUtterance(_ context.Context, _ string, _ string) (*domain.UtteranceScoreResult, error) {
	return &domain.UtteranceScoreResult{
		Delta:          30,
		MatchedSignals: []string{"contract_probe"},
	}, nil
}

func TestSSEEventContract(t *testing.T) {
	contractPath := filepath.Join("..", "..", "..", "docs", "contracts", "sse-events.json")
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("failed to read shared SSE contract at %s: %v", contractPath, err)
	}

	var contract sseEventContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("failed to parse shared SSE contract JSON: %v", err)
	}
	if len(contract.Events) == 0 {
		t.Fatalf("shared SSE contract %s must list at least one event", contractPath)
	}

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
	env.cooldownStore = repository.NewMemoryCooldownStore(func() time.Time { return env.now })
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
		AIScorer:          fixedStepScorer{},
		CooldownStore:     env.cooldownStore,
		SSEBroker:         env.sseBroker,
	})

	token, callID := env.setupActiveCall(t, "guardian-sse-contract", "0819002233")

	var (
		wireEvents    []string
		payloadEvents []string
		streamErr     error
		wg            sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		req := httptest.NewRequest(http.MethodGet, "/v1/guardian/alerts/stream?max_events=3", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := env.app.Test(req, -1)
		if err != nil {
			streamErr = err
			return
		}
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event: ") {
				wireEvents = append(wireEvents, strings.TrimSpace(strings.TrimPrefix(line, "event: ")))
			}
			if strings.HasPrefix(line, "data: ") {
				var evt domain.SSEAlertEvent
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &evt); err == nil {
					payloadEvents = append(payloadEvents, evt.EventType)
				}
			}
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for env.sseBroker.SubscriberCount("guardian-sse-contract") == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for SSE subscriber registration")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Trigger MEDIUM (30), HIGH (60), and CRITICAL (90) tiers in order.
	for _, utterance := range []string{"step-medium", "step-high", "step-critical"} {
		body, _ := json.Marshal(map[string]any{
			"call_id":      callID,
			"utterance":    utterance,
			"duration_sec": 10,
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/sip/utterance", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.app.Test(req, -1)
		if err != nil {
			t.Fatalf("POST /v1/sip/utterance failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK for utterance %q, got %d", utterance, resp.StatusCode)
		}
	}

	wg.Wait()
	if streamErr != nil {
		t.Fatalf("SSE stream error: %v", streamErr)
	}

	if !reflect.DeepEqual(wireEvents, contract.Events) {
		t.Fatalf("SSE wire event names drifted from %s:\n  got:  %v\n  want: %v", contractPath, wireEvents, contract.Events)
	}
	if !reflect.DeepEqual(payloadEvents, contract.Events) {
		t.Fatalf("SSE payload event_type values drifted from %s:\n  got:  %v\n  want: %v", contractPath, payloadEvents, contract.Events)
	}
}
