package handler

import (
	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/service"
)

// CallFeedbackRequest captures Guardian feedback after a ScreenedCall.
type CallFeedbackRequest struct {
	EndedBySeniorHangup bool `json:"ended_by_senior_hangup" example:"true"`
	FalsePositive       bool `json:"false_positive" example:"false"`
}

// CallFeedbackResponse confirms recorded call feedback.
type CallFeedbackResponse struct {
	CallID                string `json:"call_id" example:"call-123"`
	EndedBySeniorHangup   bool   `json:"ended_by_senior_hangup" example:"true"`
	ReportedFalsePositive bool   `json:"reported_false_positive" example:"false"`
}

// ValidationTelemetryHandler exposes post-call feedback and 14-day KPI summary endpoints.
type ValidationTelemetryHandler struct {
	svc *service.ValidationTelemetryService
}

// NewValidationTelemetryHandler constructs a ValidationTelemetryHandler.
func NewValidationTelemetryHandler(svc *service.ValidationTelemetryService) *ValidationTelemetryHandler {
	return &ValidationTelemetryHandler{svc: svc}
}

// RecordCallFeedback handles POST /v1/guardian/calls/:call_id/feedback.
//
// @Summary      Record Guardian feedback for a ScreenedCall
// @Description  Records whether the ProtectedSenior hung up after a high-risk warning and whether the alert was a false positive. Enforces household ownership (anti-IDOR).
// @Tags         Guardian
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string               false  "Bearer JWT token (or _bn_token cookie)"
// @Param        call_id        path      string               true   "ScreenedCall ID"
// @Param        request        body      CallFeedbackRequest  true   "Post-call outcome feedback"
// @Success      200            {object}  CallFeedbackResponse
// @Failure      400            {object}  ErrorResponse
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      404            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/guardian/calls/{call_id}/feedback [post]
func (h *ValidationTelemetryHandler) RecordCallFeedback(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	callID := c.Params("call_id")
	if callID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "missing call_id",
			Code:  "INVALID_REQUEST",
		})
	}

	var req CallFeedbackRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid JSON request body",
			Code:  "INVALID_REQUEST",
		})
	}

	updated, err := h.svc.RecordFeedback(c.UserContext(), guardianID, callID, req.EndedBySeniorHangup, req.FalsePositive)
	if err != nil {
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(CallFeedbackResponse{
		CallID:                updated.ID,
		EndedBySeniorHangup:   updated.EndedBySeniorHangup,
		ReportedFalsePositive: updated.ReportedFalsePositive,
	})
}

// GetValidationSummary handles GET /v1/validation/summary.
//
// @Summary      Get 14-day B2C validation KPI summary
// @Description  Returns aggregated PII-free 14-day validation telemetry (activation_rate, p95_latency_ms, high_risk_hangup_rate, false_positive_rate, real_paid_wtp_rate, total_households, total_screened_calls) with zero raw phone numbers, national IDs, or raw audio.
// @Tags         Validation
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string  false  "Bearer JWT token (or _bn_token cookie)"
// @Success      200            {object}  domain.ValidationSummary
// @Failure      401            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/validation/summary [get]
func (h *ValidationTelemetryHandler) GetValidationSummary(c *fiber.Ctx) error {
	summary, err := h.svc.GetSummary(c.UserContext())
	if err != nil {
		return mapDomainError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(summary)
}
