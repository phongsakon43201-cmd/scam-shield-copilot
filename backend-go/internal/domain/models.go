package domain

import "time"

// Guardian represents the paying family member and voice clone owner
// (ubiquitous language: avoid "user" or "account").
type Guardian struct {
	ID                string    `json:"id" bson:"_id"`
	PhoneE164         string    `json:"phone_e164,omitempty" bson:"phone_e164,omitempty"`
	DisplayName       string    `json:"display_name" bson:"display_name"`
	Email             string    `json:"email,omitempty" bson:"email,omitempty"`
	LineUserID        string    `json:"line_user_id,omitempty" bson:"line_user_id,omitempty"`
	RealPaidConverted bool      `json:"real_paid_converted" bson:"real_paid_converted"`
	CreatedAt         time.Time `json:"created_at" bson:"created_at"`
}

// ProtectedSenior represents the elderly family member protected via the SIP 3-Way Call Bridge
// (ubiquitous language: avoid "elderly" or "patient").
type ProtectedSenior struct {
	ID           string         `json:"id" bson:"_id"`
	GuardianID   string         `json:"guardian_id" bson:"guardian_id"`
	DisplayName  string         `json:"display_name" bson:"display_name"`
	PhoneNumbers []PhoneBinding `json:"phone_numbers" bson:"phone_numbers"`
	CreatedAt    time.Time      `json:"created_at" bson:"created_at"`
}

// PhoneBinding represents a unique 1:1 E.164 phone number bound to a Guardian household
// (maximum 2 numbers per household).
type PhoneBinding struct {
	ID         string    `json:"id" bson:"_id"`
	GuardianID string    `json:"guardian_id" bson:"guardian_id"`
	SeniorName string    `json:"senior_name" bson:"senior_name"`
	PhoneE164  string    `json:"phone_e164" bson:"phone_e164"`
	Label      string    `json:"label,omitempty" bson:"label,omitempty"`
	CreatedAt  time.Time `json:"created_at" bson:"created_at"`
}

// FairUseQuota constants for the B2C MVP plan.
const (
	DefaultFairUseLimitSeconds = 1500 // 25 minutes/month per Guardian household
	DefaultGraceMaxSeconds     = 300  // +5 minutes Soft-Cap Grace Finish mid-call
	QuotaAlert80ThresholdSec   = 1200 // 80% = 20 minutes
	QuotaAlert100ThresholdSec  = 1500 // 100% = 25 minutes
)

// FairUseQuota tracks the monthly screening allowance for a Guardian household
// (default 25 minutes = 1500 seconds/month, plus up to 5 minutes = 300 seconds Soft-Cap Grace Finish).
type FairUseQuota struct {
	GuardianID      string    `json:"guardian_id" bson:"guardian_id"`
	MonthKey        string    `json:"month_key" bson:"month_key"`
	LimitSeconds    int       `json:"limit_seconds" bson:"limit_seconds"`
	UsedSeconds     int       `json:"used_seconds" bson:"used_seconds"`
	GraceMaxSeconds int       `json:"grace_max_seconds" bson:"grace_max_seconds"`
	Alert80Sent     bool      `json:"alert_80_sent" bson:"alert_80_sent"`
	Alert100Sent    bool      `json:"alert_100_sent" bson:"alert_100_sent"`
	UpdatedAt       time.Time `json:"updated_at" bson:"updated_at"`
}

// AlertEventType enumerates SQS LINE Push notification event types.
type AlertEventType string

const (
	AlertTypeQuota80      AlertEventType = "QUOTA_80_PERCENT"
	AlertTypeQuota100     AlertEventType = "QUOTA_100_PERCENT"
	AlertTypeHighRisk     AlertEventType = "HIGH_RISK_SCAM"
	AlertTypeCriticalRisk AlertEventType = "CRITICAL_RISK_SCAM"
)

// AlertMessage represents an async LINE Push alert enqueued to AWS SQS.
type AlertMessage struct {
	Type         AlertEventType `json:"type"`
	GuardianID   string         `json:"guardian_id"`
	CallID       string         `json:"call_id,omitempty"`
	Message      string         `json:"message"`
	UpgradeCTA   string         `json:"upgrade_cta,omitempty"`
	UsedSeconds  int            `json:"used_seconds,omitempty"`
	LimitSeconds int            `json:"limit_seconds,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
}

// RiskTier represents the real-time scam risk classification tier.
type RiskTier string

const (
	RiskTierLow      RiskTier = "LOW"
	RiskTierMedium   RiskTier = "MEDIUM"
	RiskTierHigh     RiskTier = "HIGH"
	RiskTierCritical RiskTier = "CRITICAL"
)

// CallStatus represents the lifecycle state of a ScreenedCall.
type CallStatus string

const (
	CallStatusIdle     CallStatus = "IDLE"
	CallStatusActive   CallStatus = "ACTIVE"
	CallStatusGrace    CallStatus = "GRACE"
	CallStatusEnded    CallStatus = "ENDED"
	CallStatusRejected CallStatus = "REJECTED"
)

// ScreenedCall represents a Trigger-Only call routed through the SIP 3-Way Call Bridge.
type ScreenedCall struct {
	ID                    string     `json:"id" bson:"_id"`
	GuardianID            string     `json:"guardian_id" bson:"guardian_id"`
	CallerID              string     `json:"caller_id" bson:"caller_id"`
	Status                CallStatus `json:"status" bson:"status"`
	RiskScore             int        `json:"risk_score" bson:"risk_score"`
	RiskTier              RiskTier   `json:"risk_tier" bson:"risk_tier"`
	AudioInjections       int        `json:"audio_injections" bson:"audio_injections"`
	DurationSeconds       int        `json:"duration_seconds" bson:"duration_seconds"`
	GraceUsedSeconds      int        `json:"grace_used_seconds" bson:"grace_used_seconds"`
	InterventionLatencyMs int64      `json:"intervention_latency_ms" bson:"intervention_latency_ms"`
	EndedBySeniorHangup   bool       `json:"ended_by_senior_hangup" bson:"ended_by_senior_hangup"`
	ReportedFalsePositive bool       `json:"reported_false_positive" bson:"reported_false_positive"`
	MaskedTranscripts     []string   `json:"masked_transcripts,omitempty" bson:"masked_transcripts,omitempty"`
	RejectReason          string     `json:"reject_reason,omitempty" bson:"reject_reason,omitempty"`
	StartedAt             time.Time  `json:"started_at" bson:"started_at"`
	EndedAt               *time.Time `json:"ended_at,omitempty" bson:"ended_at,omitempty"`
}

// ValidationSummary aggregates PII-free 14-day B2C validation KPIs.
type ValidationSummary struct {
	WindowDays         int     `json:"window_days"`
	TotalHouseholds    int     `json:"total_households"`
	TotalScreenedCalls int     `json:"total_screened_calls"`
	ActivationRate     float64 `json:"activation_rate"`
	P95LatencyMs       int64   `json:"p95_latency_ms"`
	HighRiskHangupRate float64 `json:"high_risk_hangup_rate"`
	FalsePositiveRate  float64 `json:"false_positive_rate"`
	RealPaidWTPRate    float64 `json:"real_paid_wtp_rate"`
}

// DefaultAudioCooldown is the 30-second playback cooldown between HIGH/CRITICAL audio warnings.
const DefaultAudioCooldown = 30 * time.Second

// UtteranceScoreResult represents the FastAPI scam risk scoring output for a single utterance.
type UtteranceScoreResult struct {
	Delta          int      `json:"delta"`
	MatchedSignals []string `json:"matched_signals"`
	Dampened       bool     `json:"dampened"`
}

// SSEAlertEvent represents a real-time Server-Sent Event pushed to a Guardian's dashboard stream.
type SSEAlertEvent struct {
	EventType            string    `json:"event_type"`
	CallID               string    `json:"call_id"`
	GuardianID           string    `json:"guardian_id"`
	RiskScore            int       `json:"risk_score"`
	RiskTier             RiskTier  `json:"risk_tier"`
	InjectAudio          bool      `json:"inject_audio"`
	CooldownRemainingSec int       `json:"cooldown_remaining_sec"`
	MaskedUtterance      string    `json:"masked_utterance,omitempty"`
	MatchedSignals       []string  `json:"matched_signals,omitempty"`
	Timestamp            time.Time `json:"timestamp"`
}

// VoiceProfile represents a Guardian's PDPA Section 26 consented voice clone metadata
// and synthesized warning .mp3 reference (raw 30-second sample is never retained).
type VoiceProfile struct {
	ID                string     `json:"id" bson:"_id"`
	GuardianID        string     `json:"guardian_id" bson:"guardian_id"`
	ConsentPDPA26     bool       `json:"consent_pdpa_26" bson:"consent_pdpa_26"`
	ConsentRecordedAt *time.Time `json:"consent_recorded_at,omitempty" bson:"consent_recorded_at,omitempty"`
	WarningMP3Key     string     `json:"warning_mp3_key,omitempty" bson:"warning_mp3_key,omitempty"`
	Status            string     `json:"status" bson:"status"`
	CreatedAt         time.Time  `json:"created_at" bson:"created_at"`
	DeletedAt         *time.Time `json:"deleted_at,omitempty" bson:"deleted_at,omitempty"`
}

// OTP authentication guardrail constants.
const (
	DefaultOTPTTL         = 5 * time.Minute
	DefaultOTPCooldown    = 60 * time.Second
	DefaultOTPMaxAttempts = 5
)

// OTPChallenge represents an active 6-digit phone OTP challenge for Guardian sign-in.
type OTPChallenge struct {
	PhoneE164       string    `json:"phone_e164" bson:"_id"`
	Code            string    `json:"code" bson:"code"`
	SentAt          time.Time `json:"sent_at" bson:"sent_at"`
	ExpiresAt       time.Time `json:"expires_at" bson:"expires_at"`
	ResendAllowedAt time.Time `json:"resend_allowed_at" bson:"resend_allowed_at"`
	FailedAttempts  int       `json:"failed_attempts" bson:"failed_attempts"`
	Locked          bool      `json:"locked" bson:"locked"`
}

// WaitlistEntry stores a single normalized contact invited to the validation pilot.
type WaitlistContactKind string

const (
	WaitlistContactPhone WaitlistContactKind = "phone"
	WaitlistContactLine  WaitlistContactKind = "line"
	WaitlistContactEmail WaitlistContactKind = "email"
)

type WaitlistContactValue string

type WaitlistEntry struct {
	ContactType  WaitlistContactKind  `json:"contact_type" bson:"contact_type"`
	ContactValue WaitlistContactValue `json:"contact_value" bson:"contact_value"`
	Note         string               `json:"note,omitempty" bson:"note,omitempty"`
	CreatedAt    time.Time            `json:"created_at" bson:"created_at"`
}
