package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
)

// MemoryCooldownStore is a thread-safe in-memory Redis CooldownStore with an injectable clock.
type MemoryCooldownStore struct {
	mu      sync.Mutex
	expires map[string]time.Time
	nowFn   func() time.Time
}

// NewMemoryCooldownStore creates a MemoryCooldownStore using nowFn (defaults to time.Now().UTC()).
func NewMemoryCooldownStore(nowFn func() time.Time) *MemoryCooldownStore {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &MemoryCooldownStore{
		expires: make(map[string]time.Time),
		nowFn:   nowFn,
	}
}

// RemainingSeconds returns the remaining whole cooldown seconds (0 if inactive/expired).
func (c *MemoryCooldownStore) RemainingSeconds(_ context.Context, callID string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	exp, ok := c.expires[callID]
	if !ok {
		return 0, nil
	}
	now := c.nowFn()
	if !now.Before(exp) {
		delete(c.expires, callID)
		return 0, nil
	}
	return int(math.Ceil(exp.Sub(now).Seconds())), nil
}

// Arm sets a cooldown window for callID.
func (c *MemoryCooldownStore) Arm(_ context.Context, callID string, duration time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.expires[callID] = c.nowFn().Add(duration)
	return nil
}

// StubAIScorer is a deterministic Thai scam scorer matching the validated prototype rules
// (with legitimate bank/hospital/police dampening signals).
type StubAIScorer struct{}

// NewStubAIScorer creates a StubAIScorer.
func NewStubAIScorer() *StubAIScorer {
	return &StubAIScorer{}
}

// ScoreUtterance computes a deterministic risk delta and matched signals for Thai utterances.
func (s *StubAIScorer) ScoreUtterance(_ context.Context, _ string, utterance string) (*domain.UtteranceScoreResult, error) {
	text := strings.ToLower(strings.TrimSpace(utterance))

	highSignals := []string{
		"โอนเงิน", "บัญชีปลอดภัย", "ห้ามบอกลูกหลาน", "ห้ามบอกใคร", "หมายจับ", "ตรวจสอบบัญชี", "รหัส otp",
	}
	mediumSignals := []string{
		"เจ้าหน้าที่ตำรวจ", "เกี่ยวข้องคดี", "ฟอกเงิน", "อายัดบัญชี", "พัสดุผิดกฎหมาย",
	}
	legitDampeners := []string{
		"โรงพยาบาล", "นัดตรวจสุขภาพ", "นัดหมอ", "แจ้งยอดชำระ", "นัดหมาย",
	}

	delta := 0
	var matched []string
	for _, sig := range highSignals {
		if strings.Contains(text, sig) {
			delta += 30
			matched = append(matched, sig)
		}
	}
	for _, sig := range mediumSignals {
		if strings.Contains(text, sig) {
			delta += 20
			matched = append(matched, sig)
		}
	}

	dampened := false
	if delta == 0 {
		for _, leg := range legitDampeners {
			if strings.Contains(text, leg) {
				dampened = true
				delta = -10
				break
			}
		}
	}

	return &domain.UtteranceScoreResult{
		Delta:          delta,
		MatchedSignals: matched,
		Dampened:       dampened,
	}, nil
}

// HTTPFastAPIScorer calls the Python FastAPI service (`POST /ai/score-utterance`).
type HTTPFastAPIScorer struct {
	baseURL string
	client  *http.Client
}

// NewHTTPFastAPIScorer creates an HTTP client adapter for FastAPI scam scoring.
func NewHTTPFastAPIScorer(baseURL string, client *http.Client) *HTTPFastAPIScorer {
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	return &HTTPFastAPIScorer{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
	}
}

// ScoreUtterance calls FastAPI POST /ai/score-utterance.
func (h *HTTPFastAPIScorer) ScoreUtterance(ctx context.Context, callID, utterance string) (*domain.UtteranceScoreResult, error) {
	bodyBytes, err := json.Marshal(map[string]string{
		"call_id":   callID,
		"utterance": utterance,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/ai/score-utterance", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fastapi score-utterance returned status %d", resp.StatusCode)
	}

	var apiResp struct {
		ScoreDelta     int      `json:"score_delta"`
		Delta          int      `json:"delta"`
		MatchedSignals []string `json:"matched_signals"`
		Dampened       bool     `json:"dampened"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}

	delta := apiResp.ScoreDelta
	if delta == 0 {
		delta = apiResp.Delta
	}
	return &domain.UtteranceScoreResult{
		Delta:          delta,
		MatchedSignals: apiResp.MatchedSignals,
		Dampened:       apiResp.Dampened,
	}, nil
}
