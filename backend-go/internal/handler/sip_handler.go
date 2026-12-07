package handler

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/service"
)

// SIPInboundRequest is the payload sent by the SIP 3-Way Call Bridge on inbound call arrival.
type SIPInboundRequest struct {
	CallerID string `json:"caller_id" example:"0812345678"`
}

// SIPInboundResponse represents the edge admission or rejection decision for a SIP call.
type SIPInboundResponse struct {
	CallID            string `json:"call_id,omitempty" example:"c8f1a2b3-..."`
	GuardianID        string `json:"guardian_id,omitempty" example:"guardian-123"`
	CallerID          string `json:"caller_id" example:"+66812345678"`
	Status            string `json:"status" example:"ACTIVE"`
	Reason            string `json:"reason,omitempty" example:"UNREGISTERED_CALLER_ID"`
	BilledSeconds     int    `json:"billed_seconds" example:"0"`
	QuotaUsedSeconds  int    `json:"quota_used_seconds" example:"0"`
	QuotaLimitSeconds int    `json:"quota_limit_seconds" example:"1500"`
}

// SIPUsageRequest reports incremental real-second usage during an active ScreenedCall.
type SIPUsageRequest struct {
	CallID       string `json:"call_id" example:"c8f1a2b3-..."`
	DeltaSeconds int    `json:"delta_seconds" example:"60"`
}

// SIPHangupRequest reports the end of a ScreenedCall and any remaining billable seconds.
type SIPHangupRequest struct {
	CallID          string `json:"call_id" example:"c8f1a2b3-..."`
	DurationSeconds int    `json:"duration_seconds" example:"180"`
}

// SIPCallUsageResponse returns the updated ScreenedCall state and household FairUseQuota.
type SIPCallUsageResponse struct {
	CallID            string `json:"call_id" example:"c8f1a2b3-..."`
	GuardianID        string `json:"guardian_id" example:"guardian-123"`
	Status            string `json:"status" example:"GRACE"`
	DurationSeconds   int    `json:"duration_seconds" example:"1550"`
	GraceUsedSeconds  int    `json:"grace_used_seconds" example:"50"`
	QuotaUsedSeconds  int    `json:"quota_used_seconds" example:"1550"`
	QuotaLimitSeconds int    `json:"quota_limit_seconds" example:"1500"`
}

// SIPHandler exposes SIP 3-Way Call Bridge edge guard and quota accounting endpoints.
type SIPHandler struct {
	svc *service.SIPQuotaService
}

// NewSIPHandler constructs a SIPHandler.
func NewSIPHandler(svc *service.SIPQuotaService) *SIPHandler {
	return &SIPHandler{svc: svc}
}

// Inbound handles POST /v1/sip/inbound.
//
// @Summary      SIP inbound call edge guard
// @Description  Normalizes Caller ID to E.164, checks Redis Cache-Aside (caller_id -> guardian_id) and household FairUseQuota (25 min/month). Rejects unregistered callers or exhausted households immediately before GenSub with 0s billed.
// @Tags         SIP
// @Accept       json
// @Produce      json
// @Param        request  body      SIPInboundRequest   true  "Inbound SIP Caller ID payload"
// @Success      200      {object}  SIPInboundResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      402      {object}  SIPInboundResponse
// @Failure      403      {object}  SIPInboundResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /v1/sip/inbound [post]
func (h *SIPHandler) Inbound(c *fiber.Ctx) error {
	var req SIPInboundRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid JSON request body",
			Code:  "INVALID_REQUEST",
		})
	}

	res, err := h.svc.HandleInbound(c.UserContext(), req.CallerID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrCallerIDUnregistered):
			return c.Status(fiber.StatusForbidden).JSON(SIPInboundResponse{
				CallerID:      res.Call.CallerID,
				Status:        string(domain.CallStatusRejected),
				Reason:        res.Call.RejectReason,
				BilledSeconds: 0,
			})
		case errors.Is(err, domain.ErrFairUseQuotaExhausted):
			return c.Status(fiber.StatusPaymentRequired).JSON(SIPInboundResponse{
				GuardianID:        res.Call.GuardianID,
				CallerID:          res.Call.CallerID,
				Status:            string(domain.CallStatusRejected),
				Reason:            res.Call.RejectReason,
				BilledSeconds:     0,
				QuotaUsedSeconds:  res.Quota.UsedSeconds,
				QuotaLimitSeconds: res.Quota.LimitSeconds,
			})
		default:
			return mapDomainError(c, err)
		}
	}

	return c.Status(fiber.StatusOK).JSON(SIPInboundResponse{
		CallID:            res.Call.ID,
		GuardianID:        res.Call.GuardianID,
		CallerID:          res.Call.CallerID,
		Status:            string(res.Call.Status),
		BilledSeconds:     0,
		QuotaUsedSeconds:  res.Quota.UsedSeconds,
		QuotaLimitSeconds: res.Quota.LimitSeconds,
	})
}

// RecordUsage handles POST /v1/sip/usage.
//
// @Summary      Record mid-call ScreenedCall seconds
// @Description  Bills real seconds to the Guardian household FairUseQuota, transitions ACTIVE -> GRACE at 1500s (Soft-Cap Grace Finish up to +300s max, then ENDED), and triggers one-time SQS LINE alerts at 80% and 100%.
// @Tags         SIP
// @Accept       json
// @Produce      json
// @Param        request  body      SIPUsageRequest       true  "Incremental call usage payload"
// @Success      200      {object}  SIPCallUsageResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      404      {object}  ErrorResponse
// @Failure      409      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /v1/sip/usage [post]
func (h *SIPHandler) RecordUsage(c *fiber.Ctx) error {
	var req SIPUsageRequest
	if err := c.BodyParser(&req); err != nil || req.CallID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid SIP usage request",
			Code:  "INVALID_REQUEST",
		})
	}

	res, err := h.svc.RecordCallSeconds(c.UserContext(), req.CallID, req.DeltaSeconds, false)
	if err != nil {
		if errors.Is(err, domain.ErrCallAlreadyEnded) {
			return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "CALL_ALREADY_ENDED",
			})
		}
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(toSIPUsageResponse(res))
}

// Hangup handles POST /v1/sip/hangup.
//
// @Summary      SIP call hangup and final quota accounting
// @Description  Finalizes an active or grace ScreenedCall, bills remaining real seconds to the Guardian household FairUseQuota, and emits 80%/100% SQS LINE alerts if crossed.
// @Tags         SIP
// @Accept       json
// @Produce      json
// @Param        request  body      SIPHangupRequest      true  "SIP hangup payload"
// @Success      200      {object}  SIPCallUsageResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      404      {object}  ErrorResponse
// @Failure      409      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /v1/sip/hangup [post]
func (h *SIPHandler) Hangup(c *fiber.Ctx) error {
	var req SIPHangupRequest
	if err := c.BodyParser(&req); err != nil || req.CallID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid SIP hangup request",
			Code:  "INVALID_REQUEST",
		})
	}

	res, err := h.svc.HandleHangup(c.UserContext(), req.CallID, req.DurationSeconds)
	if err != nil {
		if errors.Is(err, domain.ErrCallAlreadyEnded) {
			return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "CALL_ALREADY_ENDED",
			})
		}
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(toSIPUsageResponse(res))
}

func toSIPUsageResponse(res *service.CallUsageResult) SIPCallUsageResponse {
	return SIPCallUsageResponse{
		CallID:            res.Call.ID,
		GuardianID:        res.Call.GuardianID,
		Status:            string(res.Call.Status),
		DurationSeconds:   res.Call.DurationSeconds,
		GraceUsedSeconds:  res.Call.GraceUsedSeconds,
		QuotaUsedSeconds:  res.Quota.UsedSeconds,
		QuotaLimitSeconds: res.Quota.LimitSeconds,
	}
}
