package domain

import "time"

// Guardian represents the paying family member and voice clone owner
// (ubiquitous language: avoid "user" or "account").
type Guardian struct {
	ID          string    `json:"id" bson:"_id"`
	DisplayName string    `json:"display_name" bson:"display_name"`
	Email       string    `json:"email,omitempty" bson:"email,omitempty"`
	LineUserID  string    `json:"line_user_id,omitempty" bson:"line_user_id,omitempty"`
	CreatedAt   time.Time `json:"created_at" bson:"created_at"`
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
	ID              string     `json:"id" bson:"_id"`
	GuardianID      string     `json:"guardian_id" bson:"guardian_id"`
	CallerID        string     `json:"caller_id" bson:"caller_id"`
	Status          CallStatus `json:"status" bson:"status"`
	RiskScore       int        `json:"risk_score" bson:"risk_score"`
	RiskTier        RiskTier   `json:"risk_tier" bson:"risk_tier"`
	AudioInjections int        `json:"audio_injections" bson:"audio_injections"`
	DurationSeconds int        `json:"duration_seconds" bson:"duration_seconds"`
	StartedAt       time.Time  `json:"started_at" bson:"started_at"`
	EndedAt         *time.Time `json:"ended_at,omitempty" bson:"ended_at,omitempty"`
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
