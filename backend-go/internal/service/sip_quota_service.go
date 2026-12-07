package service

import (
	"context"
	"errors"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

// CallUsageResult bundles the updated ScreenedCall and household FairUseQuota snapshot.
type CallUsageResult struct {
	Call  *domain.ScreenedCall
	Quota *domain.FairUseQuota
}

// SIPQuotaService enforces SIP edge admission (Caller ID E.164 + FairUseQuota),
// tracks real-second household usage, handles Soft-Cap Grace Finish (+300s max),
// and enqueues SQS LINE alerts at 80% (1200s) and 100% (1500s).
type SIPQuotaService struct {
	phoneSvc   *GuardianPhoneService
	quotaRepo  repository.FairUseQuotaRepository
	callRepo   repository.ScreenedCallRepository
	alertQueue repository.AlertQueue
	nowFn      func() time.Time
}

// NewSIPQuotaService constructs a SIPQuotaService.
func NewSIPQuotaService(
	phoneSvc *GuardianPhoneService,
	quotaRepo repository.FairUseQuotaRepository,
	callRepo repository.ScreenedCallRepository,
	alertQueue repository.AlertQueue,
) *SIPQuotaService {
	return &SIPQuotaService{
		phoneSvc:   phoneSvc,
		quotaRepo:  quotaRepo,
		callRepo:   callRepo,
		alertQueue: alertQueue,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

func (s *SIPQuotaService) currentMonthKey() string {
	return s.nowFn().Format("2006-01")
}

// HandleInbound validates an inbound SIP Caller ID against Redis Cache-Aside (fallback repo)
// and checks household FairUseQuota before admitting the call to ACTIVE screening.
func (s *SIPQuotaService) HandleInbound(ctx context.Context, rawCallerID string) (*CallUsageResult, error) {
	normalized, err := NormalizeThaiE164(rawCallerID)
	if err != nil {
		return &CallUsageResult{
			Call: &domain.ScreenedCall{
				CallerID:        rawCallerID,
				Status:          domain.CallStatusRejected,
				DurationSeconds: 0,
				RejectReason:    "UNREGISTERED_CALLER_ID",
			},
		}, domain.ErrCallerIDUnregistered
	}

	guardianID, err := s.phoneSvc.ResolveGuardianByCallerID(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrInvalidPhoneNumber) {
			return &CallUsageResult{
				Call: &domain.ScreenedCall{
					CallerID:        normalized,
					Status:          domain.CallStatusRejected,
					DurationSeconds: 0,
					RejectReason:    "UNREGISTERED_CALLER_ID",
				},
			}, domain.ErrCallerIDUnregistered
		}
		return nil, err
	}

	monthKey := s.currentMonthKey()
	quota, err := s.quotaRepo.GetOrCreate(ctx, guardianID, monthKey)
	if err != nil {
		return nil, err
	}

	if quota.UsedSeconds >= quota.LimitSeconds {
		return &CallUsageResult{
			Call: &domain.ScreenedCall{
				GuardianID:      guardianID,
				CallerID:        normalized,
				Status:          domain.CallStatusRejected,
				DurationSeconds: 0,
				RejectReason:    "FAIR_USE_QUOTA_EXHAUSTED",
			},
			Quota: quota,
		}, domain.ErrFairUseQuotaExhausted
	}

	call, err := s.callRepo.Create(ctx, domain.ScreenedCall{
		GuardianID:      guardianID,
		CallerID:        normalized,
		Status:          domain.CallStatusActive,
		RiskScore:       0,
		RiskTier:        domain.RiskTierLow,
		DurationSeconds: 0,
		StartedAt:       s.nowFn(),
	})
	if err != nil {
		return nil, err
	}

	return &CallUsageResult{
		Call:  call,
		Quota: quota,
	}, nil
}

// RecordCallSeconds bills real seconds to the Guardian household's FairUseQuota,
// applies Soft-Cap Grace Finish (+300s max mid-call), transitions to ENDED when hangup=true
// or when Grace finishes, and enqueues 80% / 100% SQS LINE alerts once per month.
func (s *SIPQuotaService) RecordCallSeconds(ctx context.Context, callID string, deltaSeconds int, hangup bool) (*CallUsageResult, error) {
	call, err := s.callRepo.GetByID(ctx, callID)
	if err != nil {
		return nil, err
	}
	if call.Status == domain.CallStatusEnded || call.Status == domain.CallStatusRejected {
		return nil, domain.ErrCallAlreadyEnded
	}
	if deltaSeconds < 0 {
		deltaSeconds = 0
	}

	monthKey := s.currentMonthKey()
	quota, crossed80, crossed100, err := s.quotaRepo.AddUsageSeconds(ctx, call.GuardianID, monthKey, deltaSeconds)
	if err != nil {
		return nil, err
	}

	beforeUsed := quota.UsedSeconds - deltaSeconds
	call.DurationSeconds += deltaSeconds

	now := s.nowFn()
	if quota.UsedSeconds >= quota.LimitSeconds {
		var graceDelta int
		if beforeUsed >= quota.LimitSeconds {
			graceDelta = deltaSeconds
		} else {
			graceDelta = quota.UsedSeconds - quota.LimitSeconds
		}
		call.GraceUsedSeconds += graceDelta

		if call.GraceUsedSeconds >= quota.GraceMaxSeconds {
			call.Status = domain.CallStatusEnded
			call.EndedAt = &now
		} else {
			call.Status = domain.CallStatusGrace
		}
	}

	if hangup && call.Status != domain.CallStatusEnded {
		call.Status = domain.CallStatusEnded
		call.EndedAt = &now
	}

	updated, err := s.callRepo.Update(ctx, *call)
	if err != nil {
		return nil, err
	}

	if s.alertQueue != nil {
		if crossed80 {
			_ = s.alertQueue.EnqueueLINEAlert(ctx, domain.AlertMessage{
				Type:         domain.AlertTypeQuota80,
				GuardianID:   call.GuardianID,
				CallID:       call.ID,
				Message:      "ใช้โควตาคัดกรองสายไปแล้ว 80% (20/25 นาที) ของเดือนนี้",
				UsedSeconds:  quota.UsedSeconds,
				LimitSeconds: quota.LimitSeconds,
				CreatedAt:    now,
			})
		}
		if crossed100 {
			_ = s.alertQueue.EnqueueLINEAlert(ctx, domain.AlertMessage{
				Type:         domain.AlertTypeQuota100,
				GuardianID:   call.GuardianID,
				CallID:       call.ID,
				Message:      "ใช้โควตาคัดกรองสายครบ 100% (25/25 นาที) แล้ว ระบบกำลังใช้ Soft-Cap Grace Finish สูงสุด +5 นาที",
				UpgradeCTA:   "อัปเกรดแพ็กเกจ Plus (60 นาที/เดือน) หรือเติมนาทีเพิ่มผ่าน Stripe",
				UsedSeconds:  quota.UsedSeconds,
				LimitSeconds: quota.LimitSeconds,
				CreatedAt:    now,
			})
		}
	}

	return &CallUsageResult{
		Call:  updated,
		Quota: quota,
	}, nil
}

// HandleHangup ends an active/grace ScreenedCall and bills its final duration seconds.
func (s *SIPQuotaService) HandleHangup(ctx context.Context, callID string, durationSeconds int) (*CallUsageResult, error) {
	return s.RecordCallSeconds(ctx, callID, durationSeconds, true)
}
