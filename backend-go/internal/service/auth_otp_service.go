package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"sync"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/repository"
)

const (
	// DefaultAuthTokenTTL is the 24-hour (86400s) lifetime of Guardian session JWTs and cookies.
	DefaultAuthTokenTTL = 24 * time.Hour
)

// OTPCooldownError wraps domain.ErrOTPCooldown with the remaining cooldown seconds.
type OTPCooldownError struct {
	RetryAfterSec int
}

func (e *OTPCooldownError) Error() string {
	return fmt.Sprintf("please wait %d seconds before requesting another OTP", e.RetryAfterSec)
}

func (e *OTPCooldownError) Unwrap() error {
	return domain.ErrOTPCooldown
}

// RequestOTPResult summarizes an issued 6-digit OTP challenge.
type RequestOTPResult struct {
	Status       string `json:"status" example:"sent"`
	PhoneE164    string `json:"phone_e164" example:"+66812345678"`
	ExpiresInSec int    `json:"expires_in_sec" example:"300"`
	CooldownSec  int    `json:"cooldown_sec" example:"60"`
	DevOTP       string `json:"dev_otp,omitempty" example:"123456"`
}

// VerifyOTPResult carries the signed JWT and authenticated Guardian profile.
type VerifyOTPResult struct {
	Token    string          `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	Guardian domain.Guardian `json:"guardian"`
}

// AuthOTPService implements phone OTP authentication with 5-minute TTL,
// 60-second resend cooldown, max 5 failed verify attempts, and HS256 JWT issuance.
type AuthOTPService struct {
	mu           sync.Mutex
	otpRepo      repository.OTPRepository
	otpSender    repository.OTPSender
	guardianRepo repository.GuardianRepository
	jwtSecret    []byte
	exposeDevOTP bool
	nowFn        func() time.Time
	ttl          time.Duration
	cooldown     time.Duration
	maxAttempts  int
	tokenTTL     time.Duration
}

// NewAuthOTPService constructs an AuthOTPService.
func NewAuthOTPService(
	otpRepo repository.OTPRepository,
	otpSender repository.OTPSender,
	guardianRepo repository.GuardianRepository,
	jwtSecret []byte,
	exposeDevOTP bool,
	nowFn func() time.Time,
) *AuthOTPService {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &AuthOTPService{
		otpRepo:      otpRepo,
		otpSender:    otpSender,
		guardianRepo: guardianRepo,
		jwtSecret:    jwtSecret,
		exposeDevOTP: exposeDevOTP,
		nowFn:        nowFn,
		ttl:          domain.DefaultOTPTTL,
		cooldown:     domain.DefaultOTPCooldown,
		maxAttempts:  domain.DefaultOTPMaxAttempts,
		tokenTTL:     DefaultAuthTokenTTL,
	}
}

// RequestOTP normalizes the phone number, enforces the 60-second resend cooldown,
// generates a 6-digit OTP with 5-minute TTL, and dispatches it via OTPSender.
func (s *AuthOTPService) RequestOTP(ctx context.Context, rawPhone string) (*RequestOTPResult, error) {
	phoneE164, err := NormalizeThaiE164(rawPhone)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	existing, err := s.otpRepo.Get(ctx, phoneE164)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if existing != nil && now.Before(existing.ResendAllowedAt) {
		rem := int(math.Ceil(existing.ResendAllowedAt.Sub(now).Seconds()))
		if rem < 1 {
			rem = 1
		}
		return nil, &OTPCooldownError{RetryAfterSec: rem}
	}

	code, err := generateSixDigitOTP()
	if err != nil {
		return nil, fmt.Errorf("generate otp: %w", err)
	}

	challenge := domain.OTPChallenge{
		PhoneE164:       phoneE164,
		Code:            code,
		SentAt:          now,
		ExpiresAt:       now.Add(s.ttl),
		ResendAllowedAt: now.Add(s.cooldown),
		FailedAttempts:  0,
		Locked:          false,
	}
	if err := s.otpRepo.Save(ctx, challenge); err != nil {
		return nil, err
	}

	if s.otpSender != nil {
		if err := s.otpSender.SendOTP(ctx, phoneE164, code); err != nil {
			_ = s.otpRepo.Delete(ctx, phoneE164)
			return nil, fmt.Errorf("send otp: %w", err)
		}
	}

	res := &RequestOTPResult{
		Status:       "sent",
		PhoneE164:    phoneE164,
		ExpiresInSec: int(s.ttl.Seconds()),
		CooldownSec:  int(s.cooldown.Seconds()),
	}
	if s.exposeDevOTP {
		res.DevOTP = code
	}
	return res, nil
}

// VerifyOTP validates the submitted 6-digit OTP using constant-time comparison,
// enforces max 5 failed attempts per challenge, creates/loads the Guardian, and signs a JWT.
func (s *AuthOTPService) VerifyOTP(ctx context.Context, rawPhone, rawCode string) (*VerifyOTPResult, error) {
	phoneE164, err := NormalizeThaiE164(rawPhone)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	ch, err := s.otpRepo.Get(ctx, phoneE164)
	if err != nil {
		s.mu.Unlock()
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrOTPInvalidOrExpired
		}
		return nil, err
	}

	if ch.Locked || ch.FailedAttempts >= s.maxAttempts {
		s.mu.Unlock()
		return nil, domain.ErrOTPMaxAttempts
	}

	now := s.nowFn()
	if !now.Before(ch.ExpiresAt) {
		s.mu.Unlock()
		return nil, domain.ErrOTPInvalidOrExpired
	}

	submitted := strings.TrimSpace(rawCode)
	matched := len(ch.Code) > 0 && subtle.ConstantTimeCompare([]byte(ch.Code), []byte(submitted)) == 1
	if !matched {
		ch.FailedAttempts++
		if ch.FailedAttempts >= s.maxAttempts {
			ch.Locked = true
			ch.Code = ""
			saveErr := s.otpRepo.Save(ctx, *ch)
			s.mu.Unlock()
			if saveErr != nil {
				return nil, saveErr
			}
			return nil, domain.ErrOTPMaxAttempts
		}
		saveErr := s.otpRepo.Save(ctx, *ch)
		s.mu.Unlock()
		if saveErr != nil {
			return nil, saveErr
		}
		return nil, domain.ErrOTPInvalidOrExpired
	}

	// Single-use OTP: invalidate immediately upon successful verification.
	delErr := s.otpRepo.Delete(ctx, phoneE164)
	s.mu.Unlock()
	if delErr != nil {
		return nil, delErr
	}

	guardian, err := s.guardianRepo.GetOrCreateByPhone(ctx, phoneE164)
	if err != nil {
		return nil, err
	}

	token, err := middleware.SignGuardianToken(s.jwtSecret, guardian.ID, s.tokenTTL)
	if err != nil {
		return nil, fmt.Errorf("sign guardian token: %w", err)
	}

	return &VerifyOTPResult{
		Token:    token,
		Guardian: *guardian,
	}, nil
}

func generateSixDigitOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
