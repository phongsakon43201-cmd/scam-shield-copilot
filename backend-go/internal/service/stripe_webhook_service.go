package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

const (
	// PlusPlanCreditSeconds is the +60-minute (3600s) credit for the Plus plan upgrade.
	PlusPlanCreditSeconds = 3600
)

// StripeWebhookResult represents the idempotent processing result of a Stripe webhook.
type StripeWebhookResult struct {
	Status          string `json:"status" example:"credited"`
	EventID         string `json:"event_id" example:"evt_123"`
	GuardianID      string `json:"guardian_id,omitempty" example:"guardian-123"`
	CreditedSeconds int    `json:"credited_seconds" example:"3600"`
	NewLimitSeconds int    `json:"new_limit_seconds,omitempty" example:"5100"`
}

// SignStripeWebhookPayload produces a valid Stripe-Signature header (`t=<ts>,v1=<hmac_sha256>`).
func SignStripeWebhookPayload(payload []byte, secret []byte, ts int64) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("t=%d,v1=%s", ts, sig)
}

// VerifyStripeSignature validates either Stripe's `t=<ts>,v1=<hex>` signature or raw hex HMAC-SHA256.
func VerifyStripeSignature(payload []byte, sigHeader string, secret []byte) bool {
	sigHeader = strings.TrimSpace(sigHeader)
	if sigHeader == "" || len(secret) == 0 {
		return false
	}

	if strings.Contains(sigHeader, "v1=") {
		var ts, v1 string
		for _, part := range strings.Split(sigHeader, ",") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) != 2 {
				continue
			}
			switch kv[0] {
			case "t":
				ts = kv[1]
			case "v1":
				v1 = kv[1]
			}
		}
		if v1 == "" {
			return false
		}
		provided, err := hex.DecodeString(v1)
		if err != nil {
			return false
		}
		mac := hmac.New(sha256.New, secret)
		if ts != "" {
			mac.Write([]byte(ts))
			mac.Write([]byte("."))
		}
		mac.Write(payload)
		return hmac.Equal(mac.Sum(nil), provided)
	}

	provided, err := hex.DecodeString(sigHeader)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	return hmac.Equal(mac.Sum(nil), provided)
}

// StripeWebhookService verifies Stripe signatures and processes quota credits idempotently.
type StripeWebhookService struct {
	webhookSecret []byte
	eventRepo     repository.StripeEventRepository
	quotaRepo     repository.FairUseQuotaRepository
	guardianRepo  repository.GuardianRepository
	nowFn         func() time.Time
}

// NewStripeWebhookService constructs a StripeWebhookService.
func NewStripeWebhookService(
	webhookSecret []byte,
	eventRepo repository.StripeEventRepository,
	quotaRepo repository.FairUseQuotaRepository,
	guardianRepo repository.GuardianRepository,
) *StripeWebhookService {
	return &StripeWebhookService{
		webhookSecret: webhookSecret,
		eventRepo:     eventRepo,
		quotaRepo:     quotaRepo,
		guardianRepo:  guardianRepo,
		nowFn:         func() time.Time { return time.Now().UTC() },
	}
}

type stripeEventPayload struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object struct {
			Metadata struct {
				GuardianID   string `json:"guardian_id"`
				Plan         string `json:"plan"`
				TopupSeconds any    `json:"topup_seconds"`
			} `json:"metadata"`
		} `json:"object"`
	} `json:"data"`
}

// HandleWebhook verifies the signature, enforces atomic event.id idempotency,
// credits FairUseQuota once, and marks Guardian as RealPaidConverted.
func (s *StripeWebhookService) HandleWebhook(ctx context.Context, rawBody []byte, sigHeader string) (*StripeWebhookResult, error) {
	if !VerifyStripeSignature(rawBody, sigHeader, s.webhookSecret) {
		return nil, domain.ErrInvalidStripeSignature
	}

	var evt stripeEventPayload
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return nil, fmt.Errorf("%w: invalid stripe event json: %v", domain.ErrInvalidWebhookPayload, err)
	}
	if strings.TrimSpace(evt.ID) == "" {
		return nil, fmt.Errorf("%w: missing stripe event id", domain.ErrInvalidWebhookPayload)
	}

	guardianID := strings.TrimSpace(evt.Data.Object.Metadata.GuardianID)

	// Atomic idempotency check BEFORE crediting FairUseQuota.
	inserted, err := s.eventRepo.RecordOnce(ctx, evt.ID, evt.Type, guardianID)
	if err != nil {
		return nil, err
	}
	if !inserted {
		return &StripeWebhookResult{
			Status:          "duplicate_ignored",
			EventID:         evt.ID,
			GuardianID:      guardianID,
			CreditedSeconds: 0,
		}, nil
	}

	if evt.Type != "checkout.session.completed" && evt.Type != "invoice.paid" {
		return &StripeWebhookResult{
			Status:  "ignored",
			EventID: evt.ID,
		}, nil
	}

	creditSec := resolveCreditSeconds(evt.Data.Object.Metadata.Plan, evt.Data.Object.Metadata.TopupSeconds)
	if guardianID == "" || creditSec <= 0 {
		return &StripeWebhookResult{
			Status:  "ignored",
			EventID: evt.ID,
		}, nil
	}

	monthKey := s.nowFn().Format("2006-01")
	quota, err := s.quotaRepo.CreditSeconds(ctx, guardianID, monthKey, creditSec)
	if err != nil {
		return nil, err
	}

	if s.guardianRepo != nil {
		if err := s.guardianRepo.MarkRealPaidConverted(ctx, guardianID); err != nil {
			return nil, err
		}
	}

	return &StripeWebhookResult{
		Status:          "credited",
		EventID:         evt.ID,
		GuardianID:      guardianID,
		CreditedSeconds: creditSec,
		NewLimitSeconds: quota.LimitSeconds,
	}, nil
}

func resolveCreditSeconds(plan string, topup any) int {
	if strings.EqualFold(strings.TrimSpace(plan), "plus_60") {
		return PlusPlanCreditSeconds
	}
	switch v := topup.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return 0
}
