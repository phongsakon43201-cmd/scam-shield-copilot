package service

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

const ValidationWindowDays = 14

// ValidationTelemetryService records Guardian post-call feedback and aggregates
// PII-free 14-day B2C validation KPIs.
type ValidationTelemetryService struct {
	phoneRepo    repository.PhoneBindingRepository
	callRepo     repository.ScreenedCallRepository
	guardianRepo repository.GuardianRepository
	nowFn        func() time.Time
}

// NewValidationTelemetryService constructs a ValidationTelemetryService.
func NewValidationTelemetryService(
	phoneRepo repository.PhoneBindingRepository,
	callRepo repository.ScreenedCallRepository,
	guardianRepo repository.GuardianRepository,
) *ValidationTelemetryService {
	return &ValidationTelemetryService{
		phoneRepo:    phoneRepo,
		callRepo:     callRepo,
		guardianRepo: guardianRepo,
		nowFn:        func() time.Time { return time.Now().UTC() },
	}
}

// RecordFeedback stores Guardian feedback for a ScreenedCall, enforcing household ownership (anti-IDOR).
func (s *ValidationTelemetryService) RecordFeedback(
	ctx context.Context,
	guardianID, callID string,
	endedBySeniorHangup, falsePositive bool,
) (*domain.ScreenedCall, error) {
	if strings.TrimSpace(guardianID) == "" {
		return nil, domain.ErrUnauthorized
	}

	call, err := s.callRepo.GetByID(ctx, callID)
	if err != nil {
		return nil, err
	}
	if call.GuardianID != guardianID {
		return nil, domain.ErrForbiddenHousehold
	}

	call.EndedBySeniorHangup = endedBySeniorHangup
	call.ReportedFalsePositive = falsePositive

	return s.callRepo.Update(ctx, *call)
}

// GetSummary computes aggregated 14-day B2C validation KPIs with zero raw PII or raw audio.
func (s *ValidationTelemetryService) GetSummary(ctx context.Context) (*domain.ValidationSummary, error) {
	cutoff := s.nowFn().Add(-time.Duration(ValidationWindowDays) * 24 * time.Hour)

	households := make(map[string]struct{})
	if s.phoneRepo != nil {
		ids, err := s.phoneRepo.ListAllGuardianIDs(ctx)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			households[id] = struct{}{}
		}
	}

	paidHouseholds := make(map[string]struct{})
	if s.guardianRepo != nil {
		guardians, err := s.guardianRepo.ListAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, g := range guardians {
			households[g.ID] = struct{}{}
			if g.RealPaidConverted {
				paidHouseholds[g.ID] = struct{}{}
			}
		}
	}

	allCalls, err := s.callRepo.ListAll(ctx)
	if err != nil {
		return nil, err
	}

	activatedHouseholds := make(map[string]struct{})
	var (
		windowCalls       int
		highRiskCalls     int
		highRiskHangups   int
		falsePositives    int
		latencies         []int64
	)

	for _, c := range allCalls {
		if c.StartedAt.Before(cutoff) {
			continue
		}
		windowCalls++
		if c.GuardianID != "" {
			households[c.GuardianID] = struct{}{}
			activatedHouseholds[c.GuardianID] = struct{}{}
		}
		latencies = append(latencies, c.InterventionLatencyMs)
		if c.ReportedFalsePositive {
			falsePositives++
		}
		if c.RiskTier == domain.RiskTierHigh || c.RiskTier == domain.RiskTierCritical {
			highRiskCalls++
			if c.EndedBySeniorHangup {
				highRiskHangups++
			}
		}
	}

	totalHouseholds := len(households)

	var activationRate, highRiskHangupRate, falsePositiveRate, realPaidWTPRate float64
	if totalHouseholds > 0 {
		activationRate = float64(len(activatedHouseholds)) / float64(totalHouseholds)
		realPaidWTPRate = float64(len(paidHouseholds)) / float64(totalHouseholds)
	}
	if highRiskCalls > 0 {
		highRiskHangupRate = float64(highRiskHangups) / float64(highRiskCalls)
	}
	if windowCalls > 0 {
		falsePositiveRate = float64(falsePositives) / float64(windowCalls)
	}

	return &domain.ValidationSummary{
		WindowDays:         ValidationWindowDays,
		TotalHouseholds:    totalHouseholds,
		TotalScreenedCalls: windowCalls,
		ActivationRate:     activationRate,
		P95LatencyMs:       computeP95(latencies),
		HighRiskHangupRate: highRiskHangupRate,
		FalsePositiveRate:  falsePositiveRate,
		RealPaidWTPRate:    realPaidWTPRate,
	}, nil
}

func computeP95(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]int64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	idx := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
