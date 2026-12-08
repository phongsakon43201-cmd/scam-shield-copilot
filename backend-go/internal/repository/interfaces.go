package repository

import (
	"context"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
)

// PhoneBindingRepository defines the persistence contract (MongoDB system of record)
// for ProtectedSenior E.164 phone bindings.
type PhoneBindingRepository interface {
	// BindPhone atomically enforces 1:1 phone uniqueness across households and maxPerHousehold per Guardian.
	BindPhone(ctx context.Context, binding domain.PhoneBinding, maxPerHousehold int) (*domain.PhoneBinding, error)

	// ListByGuardian returns all PhoneBindings belonging to the given Guardian household.
	ListByGuardian(ctx context.Context, guardianID string) ([]domain.PhoneBinding, error)

	// FindByPhoneE164 resolves a single PhoneBinding by its normalized E.164 phone number.
	FindByPhoneE164(ctx context.Context, phoneE164 string) (*domain.PhoneBinding, error)

	// UnbindPhone removes a phone binding owned by the given Guardian household.
	UnbindPhone(ctx context.Context, guardianID, phoneE164 string) error

	// ListAllGuardianIDs returns all distinct Guardian IDs that have registered phones.
	ListAllGuardianIDs(ctx context.Context) ([]string, error)
}

// CallerIDCache defines the Redis Cache-Aside contract mapping normalized E.164 caller_id -> guardian_id.
type CallerIDCache interface {
	// GetGuardianByCallerID looks up the owning guardian_id for an E.164 caller ID.
	GetGuardianByCallerID(ctx context.Context, phoneE164 string) (guardianID string, found bool, err error)

	// SetGuardianByCallerID writes or refreshes the caller_id -> guardian_id mapping with a TTL.
	SetGuardianByCallerID(ctx context.Context, phoneE164, guardianID string, ttl time.Duration) error

	// DeleteCallerID invalidates a caller_id entry from the cache.
	DeleteCallerID(ctx context.Context, phoneE164 string) error
}

// FairUseQuotaRepository manages monthly FairUseQuota state per Guardian household (Redis + MongoDB).
type FairUseQuotaRepository interface {
	GetOrCreate(ctx context.Context, guardianID, monthKey string) (*domain.FairUseQuota, error)
	AddUsageSeconds(ctx context.Context, guardianID, monthKey string, deltaSec int) (quota *domain.FairUseQuota, crossed80 bool, crossed100 bool, err error)
	CreditSeconds(ctx context.Context, guardianID, monthKey string, addSec int) (*domain.FairUseQuota, error)
}

// ScreenedCallRepository stores active and completed ScreenedCall sessions.
type ScreenedCallRepository interface {
	Create(ctx context.Context, call domain.ScreenedCall) (*domain.ScreenedCall, error)
	GetByID(ctx context.Context, callID string) (*domain.ScreenedCall, error)
	Update(ctx context.Context, call domain.ScreenedCall) (*domain.ScreenedCall, error)
	ListAll(ctx context.Context) ([]domain.ScreenedCall, error)
}

// AlertQueue defines the AWS SQS edge for async LINE Push alerts.
type AlertQueue interface {
	EnqueueLINEAlert(ctx context.Context, msg domain.AlertMessage) error
}

// VoiceProfileRepository persists PDPA Section 26 VoiceProfile metadata.
type VoiceProfileRepository interface {
	Save(ctx context.Context, profile domain.VoiceProfile) (*domain.VoiceProfile, error)
	GetByGuardian(ctx context.Context, guardianID string) (*domain.VoiceProfile, error)
	DeleteByGuardian(ctx context.Context, guardianID string) error
}

// VoiceProfileCache caches guardian_id -> warning_mp3_key in Redis for fast playback lookups.
type VoiceProfileCache interface {
	GetWarningMP3Key(ctx context.Context, guardianID string) (string, bool, error)
	SetWarningMP3Key(ctx context.Context, guardianID, mp3Key string, ttl time.Duration) error
	DeleteVoiceProfile(ctx context.Context, guardianID string) error
}

// ObjectStorage abstracts AWS S3 operations for transient 30s samples and synthesized warning .mp3 files.
type ObjectStorage interface {
	PutObject(ctx context.Context, key string, data []byte, contentType string) error
	DeleteObject(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

// AISynthesizer abstracts the Python FastAPI voice synthesis client.
type AISynthesizer interface {
	SynthesizeWarningMP3(ctx context.Context, guardianID, sampleS3Key, warningText string, sampleAudio []byte) ([]byte, error)
}

// AIScorer abstracts the Python FastAPI real-time Thai utterance scam scoring client.
type AIScorer interface {
	ScoreUtterance(ctx context.Context, callID, utterance string) (*domain.UtteranceScoreResult, error)
}

// CooldownStore tracks the per-call 30-second audio injection cooldown in Redis.
type CooldownStore interface {
	RemainingSeconds(ctx context.Context, callID string) (int, error)
	Arm(ctx context.Context, callID string, duration time.Duration) error
}

// StripeEventRepository enforces atomic event.id idempotency for Stripe webhooks (MongoDB unique index).
type StripeEventRepository interface {
	RecordOnce(ctx context.Context, eventID, eventType, guardianID string) (inserted bool, err error)
}

// GuardianRepository stores Guardian conversion and profile metadata.
type GuardianRepository interface {
	GetOrCreateByPhone(ctx context.Context, phoneE164 string) (*domain.Guardian, error)
	GetByID(ctx context.Context, guardianID string) (*domain.Guardian, error)
	MarkRealPaidConverted(ctx context.Context, guardianID string) error
	UpdateLineUserID(ctx context.Context, guardianID, lineUserID string) error
	IsRealPaidConverted(ctx context.Context, guardianID string) (bool, error)
	ListAll(ctx context.Context) ([]domain.Guardian, error)
}

// OTPRepository stores active phone OTP challenges with TTL and attempt tracking.
type OTPRepository interface {
	Get(ctx context.Context, phoneE164 string) (*domain.OTPChallenge, error)
	Save(ctx context.Context, challenge domain.OTPChallenge) error
	Delete(ctx context.Context, phoneE164 string) error
}

// WaitlistRepository stores normalized public validation-pilot contact submissions.
// CreateOnce returns inserted=false when the contact already exists.
type WaitlistRepository interface {
	CreateOnce(ctx context.Context, entry domain.WaitlistEntry) (inserted bool, err error)
}

// OTPSender delivers 6-digit OTP codes to a Guardian's phone number (SMS gateway or dev stub).
type OTPSender interface {
	SendOTP(ctx context.Context, phoneE164, code string) error
}

// CheckoutSessionInput carries parameters for creating a Stripe Checkout session.
type CheckoutSessionInput struct {
	GuardianID string
	Plan       string
	SuccessURL string
	CancelURL  string
}

// CheckoutSessionOutput holds the created Checkout session identifier and redirect URL.
type CheckoutSessionOutput struct {
	SessionID   string
	CheckoutURL string
}

// CheckoutSessionCreator abstracts Stripe Checkout session creation for Plus upgrades and top-ups.
type CheckoutSessionCreator interface {
	CreateCheckoutSession(ctx context.Context, input CheckoutSessionInput) (*CheckoutSessionOutput, error)
}
