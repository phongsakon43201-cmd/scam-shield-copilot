package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

const (
	// MaxPhonesPerHousehold is the MVP limit of ProtectedSenior phone numbers per Guardian household.
	MaxPhonesPerHousehold = 2

	// DefaultCallerIDCacheTTL is the default Redis Cache-Aside TTL for caller_id -> guardian_id mappings.
	DefaultCallerIDCacheTTL = 15 * time.Minute
)

// GuardianPhoneService orchestrates ProtectedSenior E.164 phone registration, listing,
// household quota enforcement, 1:1 uniqueness, and Redis Cache-Aside synchronization.
type GuardianPhoneService struct {
	repo     repository.PhoneBindingRepository
	cache    repository.CallerIDCache
	cacheTTL time.Duration
}

// NewGuardianPhoneService constructs a GuardianPhoneService.
func NewGuardianPhoneService(repo repository.PhoneBindingRepository, cache repository.CallerIDCache) *GuardianPhoneService {
	return &GuardianPhoneService{
		repo:     repo,
		cache:    cache,
		cacheTTL: DefaultCallerIDCacheTTL,
	}
}

// RegisterPhoneInput captures the validated input required to bind a ProtectedSenior phone number.
type RegisterPhoneInput struct {
	GuardianID  string
	PhoneNumber string
	SeniorName  string
	Label       string
}

// RegisterPhone normalizes a Thai/E.164 phone number, persists it atomically (max 2 per household,
// 1:1 unique across households), and writes through to Redis Cache-Aside.
func (s *GuardianPhoneService) RegisterPhone(ctx context.Context, input RegisterPhoneInput) (*domain.PhoneBinding, error) {
	if strings.TrimSpace(input.GuardianID) == "" {
		return nil, domain.ErrUnauthorized
	}

	normalized, err := NormalizeThaiE164(input.PhoneNumber)
	if err != nil {
		return nil, err
	}

	binding := domain.PhoneBinding{
		GuardianID: input.GuardianID,
		SeniorName: strings.TrimSpace(input.SeniorName),
		PhoneE164:  normalized,
		Label:      strings.TrimSpace(input.Label),
	}

	created, err := s.repo.BindPhone(ctx, binding, MaxPhonesPerHousehold)
	if err != nil {
		return nil, err
	}

	// Write-through to Redis Cache-Aside for fast SIP edge lookup (caller_id -> guardian_id).
	if s.cache != nil {
		_ = s.cache.SetGuardianByCallerID(ctx, created.PhoneE164, created.GuardianID, s.cacheTTL)
	}

	return created, nil
}

// ListPhones returns all ProtectedSenior phone bindings owned by the authenticated Guardian household.
func (s *GuardianPhoneService) ListPhones(ctx context.Context, guardianID string) ([]domain.PhoneBinding, error) {
	if strings.TrimSpace(guardianID) == "" {
		return nil, domain.ErrUnauthorized
	}

	bindings, err := s.repo.ListByGuardian(ctx, guardianID)
	if err != nil {
		return nil, err
	}

	// Keep Cache-Aside warm on read.
	if s.cache != nil {
		for _, b := range bindings {
			_ = s.cache.SetGuardianByCallerID(ctx, b.PhoneE164, b.GuardianID, s.cacheTTL)
		}
	}

	return bindings, nil
}

// ResolveGuardianByCallerID implements the Redis Cache-Aside read path for SIP edge authentication.
func (s *GuardianPhoneService) ResolveGuardianByCallerID(ctx context.Context, rawCallerID string) (string, error) {
	normalized, err := NormalizeThaiE164(rawCallerID)
	if err != nil {
		return "", err
	}

	if s.cache != nil {
		if guardianID, found, cacheErr := s.cache.GetGuardianByCallerID(ctx, normalized); cacheErr == nil && found {
			return guardianID, nil
		}
	}

	binding, err := s.repo.FindByPhoneE164(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.ErrNotFound
		}
		return "", err
	}

	if s.cache != nil {
		_ = s.cache.SetGuardianByCallerID(ctx, binding.PhoneE164, binding.GuardianID, s.cacheTTL)
	}

	return binding.GuardianID, nil
}

// UnbindPhone removes a phone binding for a Guardian and invalidates its Redis Cache-Aside entry.
func (s *GuardianPhoneService) UnbindPhone(ctx context.Context, guardianID, rawPhone string) error {
	normalized, err := NormalizeThaiE164(rawPhone)
	if err != nil {
		return err
	}
	if err := s.repo.UnbindPhone(ctx, guardianID, normalized); err != nil {
		return err
	}
	if s.cache != nil {
		_ = s.cache.DeleteCallerID(ctx, normalized)
	}
	return nil
}

// NormalizeThaiE164 normalizes Thai local numbers (mobile 0[689]xxxxxxxx, landline 0[23457]xxxxxxx),
// Thailand numbers without '+' (66...), and general E.164 numbers (+[1-9]...) into strict E.164 format.
func NormalizeThaiE164(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", domain.ErrInvalidPhoneNumber
	}

	var b strings.Builder
	for i, r := range trimmed {
		switch {
		case r == '+' && i == 0:
			b.WriteRune(r)
		case unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '-' || r == ' ' || r == '(' || r == ')' || r == '.':
			continue
		default:
			return "", domain.ErrInvalidPhoneNumber
		}
	}

	cleaned := b.String()
	if cleaned == "" || cleaned == "+" {
		return "", domain.ErrInvalidPhoneNumber
	}

	// Case 1: Already has leading '+' -> validate strict E.164 (+ followed by 8..15 digits, first non-zero)
	if strings.HasPrefix(cleaned, "+") {
		digits := cleaned[1:]
		if len(digits) < 8 || len(digits) > 15 || digits[0] == '0' {
			return "", domain.ErrInvalidPhoneNumber
		}
		// Extra validation for Thai numbers (+66)
		if strings.HasPrefix(digits, "66") {
			if !isValidThaiNationalNumber(digits[2:]) {
				return "", domain.ErrInvalidPhoneNumber
			}
		}
		return cleaned, nil
	}

	// Case 2: Local Thai number starting with '0'
	if strings.HasPrefix(cleaned, "0") {
		national := cleaned[1:]
		if !isValidThaiNationalNumber(national) {
			return "", domain.ErrInvalidPhoneNumber
		}
		return "+66" + national, nil
	}

	// Case 3: Thai country code without '+' (e.g. 66812345678 or 6621234567)
	if strings.HasPrefix(cleaned, "66") {
		national := cleaned[2:]
		if isValidThaiNationalNumber(national) {
			return "+66" + national, nil
		}
	}

	return "", domain.ErrInvalidPhoneNumber
}

func isValidThaiNationalNumber(national string) bool {
	if len(national) == 9 {
		// Thai mobile numbers: 6x, 8x, 9x (9 digits after +66)
		first := national[0]
		return first == '6' || first == '8' || first == '9'
	}
	if len(national) == 8 {
		// Thai landline numbers: 2x, 3x, 4x, 5x, 7x (8 digits after +66)
		first := national[0]
		return first == '2' || first == '3' || first == '4' || first == '5' || first == '7'
	}
	return false
}
