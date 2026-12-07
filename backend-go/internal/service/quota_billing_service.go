package service

import (
	"context"
	"math"
	"strings"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

// GuardianQuotaSummary is the Guardian-facing monthly FairUseQuota summary.
type GuardianQuotaSummary struct {
	GuardianID      string  `json:"guardian_id" example:"guardian-123"`
	MonthKey        string  `json:"month_key" example:"2026-12"`
	UsedSeconds     int     `json:"used_seconds" example:"1200"`
	LimitSeconds    int     `json:"limit_seconds" example:"1500"`
	GraceMaxSeconds int     `json:"grace_max_seconds" example:"300"`
	UsedMinutes     float64 `json:"used_minutes" example:"20"`
	LimitMinutes    float64 `json:"limit_minutes" example:"25"`
	PercentUsed     float64 `json:"percent_used" example:"80"`
	InGraceEligible bool    `json:"in_grace_eligible" example:"true"`
	PlanTier        string  `json:"plan_tier" example:"free"`
}

// BillingCheckoutResult holds the created Checkout redirect URL and session metadata.
type BillingCheckoutResult struct {
	CheckoutURL string `json:"checkout_url" example:"https://checkout.stripe.com/c/pay/cs_dev_plus_60_000001"`
	SessionID   string `json:"session_id" example:"cs_dev_plus_60_000001"`
	Plan        string `json:"plan" example:"plus_60"`
}

// QuotaBillingService serves Guardian FairUseQuota reads and Stripe Checkout session creation.
type QuotaBillingService struct {
	quotaRepo       repository.FairUseQuotaRepository
	guardianRepo    repository.GuardianRepository
	stripeEventRepo repository.StripeEventRepository
	checkoutCreator repository.CheckoutSessionCreator
	frontendOrigin  string
	nowFn           func() time.Time
}

// NewQuotaBillingService constructs a QuotaBillingService.
func NewQuotaBillingService(
	quotaRepo repository.FairUseQuotaRepository,
	guardianRepo repository.GuardianRepository,
	stripeEventRepo repository.StripeEventRepository,
	checkoutCreator repository.CheckoutSessionCreator,
	frontendOrigin string,
	nowFn func() time.Time,
) *QuotaBillingService {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &QuotaBillingService{
		quotaRepo:       quotaRepo,
		guardianRepo:    guardianRepo,
		stripeEventRepo: stripeEventRepo,
		checkoutCreator: checkoutCreator,
		frontendOrigin:  strings.TrimRight(strings.TrimSpace(frontendOrigin), "/"),
		nowFn:           nowFn,
	}
}

// FrontendOrigin returns the configured frontend origin used for billing redirects.
func (s *QuotaBillingService) FrontendOrigin() string {
	return s.frontendOrigin
}

// CompleteDevCheckout applies one development Plus upgrade per Guardian and month.
func (s *QuotaBillingService) CompleteDevCheckout(ctx context.Context, guardianID string) error {
	guardianID = strings.TrimSpace(guardianID)
	if guardianID == "" {
		return domain.ErrUnauthorized
	}

	monthKey := s.nowFn().Format("2006-01")
	inserted, err := s.stripeEventRepo.RecordOnce(ctx, "dev-checkout:"+guardianID+":"+monthKey, "dev.checkout.completed", guardianID)
	if err != nil {
		return err
	}
	if !inserted {
		return nil
	}

	_, err = s.quotaRepo.CreditSeconds(ctx, guardianID, monthKey, PlusPlanCreditSeconds)
	return err
}

// GetGuardianQuota returns the Guardian's current monthly FairUseQuota summary
// (creating the default 25-minute / 1500-second record if absent).
func (s *QuotaBillingService) GetGuardianQuota(ctx context.Context, guardianID string) (*GuardianQuotaSummary, error) {
	if strings.TrimSpace(guardianID) == "" {
		return nil, domain.ErrUnauthorized
	}

	monthKey := s.nowFn().Format("2006-01")
	q, err := s.quotaRepo.GetOrCreate(ctx, guardianID, monthKey)
	if err != nil {
		return nil, err
	}

	isPaid := false
	if s.guardianRepo != nil {
		if paid, err := s.guardianRepo.IsRealPaidConverted(ctx, guardianID); err == nil {
			isPaid = paid
		}
	}

	planTier := "free"
	if isPaid || q.LimitSeconds > domain.DefaultFairUseLimitSeconds {
		planTier = "plus_60"
	}

	usedMinutes := math.Round((float64(q.UsedSeconds)/60.0)*10) / 10
	limitMinutes := math.Round((float64(q.LimitSeconds)/60.0)*10) / 10

	percentUsed := 0.0
	if q.LimitSeconds > 0 {
		pct := (float64(q.UsedSeconds) / float64(q.LimitSeconds)) * 100.0
		if pct > 100.0 {
			pct = 100.0
		}
		percentUsed = math.Round(pct*10) / 10
	}

	inGraceEligible := q.GraceMaxSeconds > 0 && q.UsedSeconds < (q.LimitSeconds+q.GraceMaxSeconds)

	return &GuardianQuotaSummary{
		GuardianID:      q.GuardianID,
		MonthKey:        q.MonthKey,
		UsedSeconds:     q.UsedSeconds,
		LimitSeconds:    q.LimitSeconds,
		GraceMaxSeconds: q.GraceMaxSeconds,
		UsedMinutes:     usedMinutes,
		LimitMinutes:    limitMinutes,
		PercentUsed:     percentUsed,
		InGraceEligible: inGraceEligible,
		PlanTier:        planTier,
	}, nil
}

// CreateCheckoutSession validates the requested billing plan and creates a Checkout session
// configured with FRONTEND_ORIGIN success and cancel return URLs.
func (s *QuotaBillingService) CreateCheckoutSession(ctx context.Context, guardianID, rawPlan string) (*BillingCheckoutResult, error) {
	if strings.TrimSpace(guardianID) == "" {
		return nil, domain.ErrUnauthorized
	}

	plan := strings.TrimSpace(rawPlan)
	if plan == "" {
		plan = "plus_60"
	}
	switch plan {
	case "plus_60", "topup_30":
		// Supported plans
	default:
		return nil, domain.ErrInvalidBillingPlan
	}

	successURL := s.frontendOrigin + "/?checkout=success"
	cancelURL := s.frontendOrigin + "/?checkout=cancel"

	out, err := s.checkoutCreator.CreateCheckoutSession(ctx, repository.CheckoutSessionInput{
		GuardianID: guardianID,
		Plan:       plan,
		SuccessURL: successURL,
		CancelURL:  cancelURL,
	})
	if err != nil {
		return nil, err
	}

	return &BillingCheckoutResult{
		CheckoutURL: out.CheckoutURL,
		SessionID:   out.SessionID,
		Plan:        plan,
	}, nil
}
