package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/repository"
)

var (
	thaiIDRegex = regexp.MustCompile(`\b\d[- ]?\d{4}[- ]?\d{5}[- ]?\d{2}[- ]?\d\b`)
	phoneRegex  = regexp.MustCompile(`(?:\+66|0)[- ]?\d{1,2}[- ]?\d{3,4}[- ]?\d{3,4}\b`)
)

// MaskPII redacts 13-digit Thai national IDs and Thai/E.164 phone numbers from transcript snippets.
func MaskPII(text string) string {
	masked := thaiIDRegex.ReplaceAllString(text, "[MASKED_THAI_ID]")
	masked = phoneRegex.ReplaceAllString(masked, "[MASKED_PHONE]")
	return masked
}

// UtteranceInput is the input to real-time ScreenedCall risk evaluation.
type UtteranceInput struct {
	CallID      string
	Utterance   string
	DurationSec int
}

// UtteranceOutcome captures the Risk State Machine decision for an utterance.
type UtteranceOutcome struct {
	CallID               string            `json:"call_id"`
	GuardianID           string            `json:"guardian_id"`
	CallStatus           domain.CallStatus `json:"call_status"`
	RiskScore            int               `json:"risk_score"`
	RiskTier             domain.RiskTier   `json:"risk_tier"`
	InjectAudio          bool              `json:"inject_audio"`
	VoiceProfileAudioKey string            `json:"voice_profile_audio_key,omitempty"`
	CooldownRemainingSec int               `json:"cooldown_remaining_sec"`
	MaskedUtterance      string            `json:"masked_utterance"`
	MatchedSignals       []string          `json:"matched_signals,omitempty"`
	DurationSeconds      int               `json:"duration_seconds"`
	QuotaUsedSeconds     int               `json:"quota_used_seconds"`
}

// RiskScreeningService orchestrates real-time utterance scoring, Risk State Machine transitions,
// 30-second audio cooldown, SSE fan-out, SQS LINE Push, and PII-masked transcript storage.
type RiskScreeningService struct {
	callRepo         repository.ScreenedCallRepository
	sipQuotaSvc      *SIPQuotaService
	aiScorer         repository.AIScorer
	cooldownStore    repository.CooldownStore
	voiceCache       repository.VoiceProfileCache
	voiceRepo        repository.VoiceProfileRepository
	alertQueue       repository.AlertQueue
	sseBroker        *sse.Broker
	cooldownDuration time.Duration
}

// NewRiskScreeningService constructs a RiskScreeningService.
func NewRiskScreeningService(
	callRepo repository.ScreenedCallRepository,
	sipQuotaSvc *SIPQuotaService,
	aiScorer repository.AIScorer,
	cooldownStore repository.CooldownStore,
	voiceCache repository.VoiceProfileCache,
	voiceRepo repository.VoiceProfileRepository,
	alertQueue repository.AlertQueue,
	sseBroker *sse.Broker,
) *RiskScreeningService {
	return &RiskScreeningService{
		callRepo:         callRepo,
		sipQuotaSvc:      sipQuotaSvc,
		aiScorer:         aiScorer,
		cooldownStore:    cooldownStore,
		voiceCache:       voiceCache,
		voiceRepo:        voiceRepo,
		alertQueue:       alertQueue,
		sseBroker:        sseBroker,
		cooldownDuration: domain.DefaultAudioCooldown,
	}
}

// ProcessUtterance evaluates an incoming call utterance against the validated Risk State Machine.
// Zero raw call audio is ever persisted to S3.
func (s *RiskScreeningService) ProcessUtterance(ctx context.Context, input UtteranceInput) (*UtteranceOutcome, error) {
	started := time.Now()
	durationSec := input.DurationSec
	if durationSec <= 0 {
		durationSec = 10
	}

	// Advance call duration & FairUseQuota / Soft-Cap Grace Finish state.
	usageRes, err := s.sipQuotaSvc.RecordCallSeconds(ctx, input.CallID, durationSec, false)
	if err != nil {
		return nil, err
	}
	call := usageRes.Call

	scoreRes, err := s.aiScorer.ScoreUtterance(ctx, call.ID, input.Utterance)
	if err != nil {
		return nil, err
	}

	newScore := clampScore(call.RiskScore + scoreRes.Delta)
	tier := classifyRiskTier(newScore)
	masked := MaskPII(strings.TrimSpace(input.Utterance))

	call.RiskScore = newScore
	call.RiskTier = tier
	if masked != "" {
		call.MaskedTranscripts = append(call.MaskedTranscripts, masked)
	}

	var (
		injectAudio          bool
		voiceProfileAudioKey string
		cooldownRemainingSec int
	)

	now := time.Now().UTC()

	switch tier {
	case domain.RiskTierLow:
		// Log masked metadata only; no SSE, no SQS, no audio injection.

	case domain.RiskTierMedium:
		// Quiet SSE warning to owning Guardian only; no audio injection, no SQS.
		if s.sseBroker != nil {
			s.sseBroker.Publish(call.GuardianID, domain.SSEAlertEvent{
				EventType:            "MEDIUM_RISK_WARNING",
				CallID:               call.ID,
				GuardianID:           call.GuardianID,
				RiskScore:            newScore,
				RiskTier:             tier,
				InjectAudio:          false,
				CooldownRemainingSec: 0,
				MaskedUtterance:      masked,
				MatchedSignals:       scoreRes.MatchedSignals,
				Timestamp:            now,
			})
		}

	case domain.RiskTierHigh, domain.RiskTierCritical:
		// Enforce 30-second audio cooldown per call.
		if s.cooldownStore != nil {
			rem, err := s.cooldownStore.RemainingSeconds(ctx, call.ID)
			if err != nil {
				return nil, err
			}
			cooldownRemainingSec = rem
		}

		if cooldownRemainingSec == 0 {
			injectAudio = true
			call.AudioInjections++
			if s.cooldownStore != nil {
				_ = s.cooldownStore.Arm(ctx, call.ID, s.cooldownDuration)
			}
			voiceProfileAudioKey = s.resolveVoiceAudioKey(ctx, call.GuardianID)
		}

		// Broadcast SSE Critical Alert to owning Guardian.
		if s.sseBroker != nil {
			evtType := "HIGH_RISK_CRITICAL"
			if tier == domain.RiskTierCritical {
				evtType = "CRITICAL_RISK_ALERT"
			}
			s.sseBroker.Publish(call.GuardianID, domain.SSEAlertEvent{
				EventType:            evtType,
				CallID:               call.ID,
				GuardianID:           call.GuardianID,
				RiskScore:            newScore,
				RiskTier:             tier,
				InjectAudio:          injectAudio,
				CooldownRemainingSec: cooldownRemainingSec,
				MaskedUtterance:      masked,
				MatchedSignals:       scoreRes.MatchedSignals,
				Timestamp:            now,
			})
		}

		// Enqueue durable SQS LINE Push Alert.
		if s.alertQueue != nil {
			alertType := domain.AlertTypeHighRisk
			if tier == domain.RiskTierCritical {
				alertType = domain.AlertTypeCriticalRisk
			}
			_ = s.alertQueue.EnqueueLINEAlert(ctx, domain.AlertMessage{
				Type:       alertType,
				GuardianID: call.GuardianID,
				CallID:     call.ID,
				Message:    "แจ้งเตือนด่วน! ตรวจพบความเสี่ยงมิจฉาชีพระดับ " + string(tier) + " ระหว่างสายของคนในครอบครัว",
				CreatedAt:  now,
			})
		}
	}

	elapsedMs := time.Since(started).Milliseconds()
	if elapsedMs > call.InterventionLatencyMs {
		call.InterventionLatencyMs = elapsedMs
	}

	updated, err := s.callRepo.Update(ctx, *call)
	if err != nil {
		return nil, err
	}

	return &UtteranceOutcome{
		CallID:               updated.ID,
		GuardianID:           updated.GuardianID,
		CallStatus:           updated.Status,
		RiskScore:            updated.RiskScore,
		RiskTier:             updated.RiskTier,
		InjectAudio:          injectAudio,
		VoiceProfileAudioKey: voiceProfileAudioKey,
		CooldownRemainingSec: cooldownRemainingSec,
		MaskedUtterance:      masked,
		MatchedSignals:       scoreRes.MatchedSignals,
		DurationSeconds:      updated.DurationSeconds,
		QuotaUsedSeconds:     usageRes.Quota.UsedSeconds,
	}, nil
}

func (s *RiskScreeningService) resolveVoiceAudioKey(ctx context.Context, guardianID string) string {
	if s.voiceCache != nil {
		if key, found, err := s.voiceCache.GetWarningMP3Key(ctx, guardianID); err == nil && found {
			return key
		}
	}
	if s.voiceRepo != nil {
		if vp, err := s.voiceRepo.GetByGuardian(ctx, guardianID); err == nil && vp != nil {
			return vp.WarningMP3Key
		}
	}
	return ""
}

func clampScore(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func classifyRiskTier(score int) domain.RiskTier {
	switch {
	case score >= 75:
		return domain.RiskTierCritical
	case score >= 50:
		return domain.RiskTierHigh
	case score >= 25:
		return domain.RiskTierMedium
	default:
		return domain.RiskTierLow
	}
}
