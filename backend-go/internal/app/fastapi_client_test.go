package app_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

func TestHTTPFastAPIClients_ScorerAndSynthesizer(t *testing.T) {
	expectedMP3 := []byte("ID3\x03\x00\x00\x00\x00\x00\x00fastapi-synthesized-mp3")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ai/score-utterance":
			var req struct {
				CallID    string `json:"call_id"`
				Utterance string `json:"utterance"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.CallID == "" || req.Utterance == "" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			if strings.Contains(req.Utterance, "error-500") {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"score":           60,
				"delta":           60,
				"risk_level":      "HIGH",
				"matched_signals": []string{"โอนเงิน", "ห้ามบอกลูกหลาน"},
			})
		case "/ai/voice-profile/synthesize":
			var req struct {
				GuardianID     string `json:"guardian_id"`
				ConsentGranted bool   `json:"consent_granted"`
				SampleBase64   string `json:"sample_base64"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !req.ConsentGranted || req.GuardianID == "" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			if sample, err := base64.StdEncoding.DecodeString(req.SampleBase64); err != nil || string(sample) != "sample-audio-source" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"voice_profile_id": "vp-test-1",
				"guardian_id":      req.GuardianID,
				"audio_mp3_base64": base64.StdEncoding.EncodeToString(expectedMP3),
				"duration_sec":     4.5,
				"content_type":     "audio/mpeg",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	scorer := repository.NewHTTPFastAPIScorer(srv.URL, srv.Client())
	res, err := scorer.ScoreUtterance(context.Background(), "call-http-1", "รีบโอนเงินห้ามบอกลูกหลาน")
	if err != nil {
		t.Fatalf("ScoreUtterance failed: %v", err)
	}
	if res.Delta != 60 || len(res.MatchedSignals) != 2 {
		t.Fatalf("unexpected score result: %+v", res)
	}

	if _, err := scorer.ScoreUtterance(context.Background(), "call-http-1", "error-500"); err == nil {
		t.Fatalf("expected error on 500 response from FastAPI scorer")
	}

	synth := repository.NewHTTPFastAPISynthesizer(srv.URL, srv.Client())
	mp3Bytes, err := synth.SynthesizeWarningMP3(context.Background(), "guardian-http-1", "samples/guardian-http-1/sample.wav", "ระวังมิจฉาชีพ", []byte("sample-audio-source"))
	if err != nil {
		t.Fatalf("SynthesizeWarningMP3 failed: %v", err)
	}
	if string(mp3Bytes) != string(expectedMP3) {
		t.Fatalf("unexpected mp3 bytes: got %q, want %q", string(mp3Bytes), string(expectedMP3))
	}
}

func TestMemoryScreenedCallRepository_GetByIDDeepCopiesTranscripts(t *testing.T) {
	repo := repository.NewMemoryScreenedCallRepository()
	created, err := repo.Create(context.Background(), domain.ScreenedCall{
		ID:                "call-deepcopy-1",
		GuardianID:        "guardian-1",
		CallerID:          "+66812345678",
		Status:            domain.CallStatusActive,
		MaskedTranscripts: []string{"utterance-1"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// Mutate caller's slice on created copy
	created.MaskedTranscripts[0] = "mutated-after-create"

	fetched, err := repo.GetByID(context.Background(), "call-deepcopy-1")
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if fetched.MaskedTranscripts[0] != "utterance-1" {
		t.Fatalf("expected stored transcript %q, got %q", "utterance-1", fetched.MaskedTranscripts[0])
	}

	// Mutate fetched slice and verify subsequent GetByID is unaffected
	fetched.MaskedTranscripts[0] = "mutated-after-get"
	fetchedAgain, err := repo.GetByID(context.Background(), "call-deepcopy-1")
	if err != nil {
		t.Fatalf("second GetByID failed: %v", err)
	}
	if fetchedAgain.MaskedTranscripts[0] != "utterance-1" {
		t.Fatalf("expected isolated copy %q, got %q", "utterance-1", fetchedAgain.MaskedTranscripts[0])
	}
}
