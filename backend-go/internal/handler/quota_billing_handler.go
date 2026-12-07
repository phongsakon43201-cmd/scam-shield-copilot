package handler

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/service"
)

// BillingCheckoutRequest is the JSON body for POST /v1/billing/checkout.
type BillingCheckoutRequest struct {
	Plan string `json:"plan" example:"plus_60"`
}

// QuotaBillingHandler exposes HTTP endpoints for Guardian FairUseQuota summary and Stripe Checkout.
type QuotaBillingHandler struct {
	svc *service.QuotaBillingService
}

// NewQuotaBillingHandler constructs a QuotaBillingHandler.
func NewQuotaBillingHandler(svc *service.QuotaBillingService) *QuotaBillingHandler {
	return &QuotaBillingHandler{svc: svc}
}

// GetQuota handles GET /v1/guardian/quota.
//
// @Summary      Get monthly FairUseQuota summary for authenticated Guardian
// @Description  Returns the authenticated Guardian's current monthly FairUseQuota usage, 25-minute limit, +5-minute Soft-Cap Grace Finish eligibility, and plan tier (creating the default 1500s quota if absent).
// @Tags         Guardian
// @Produce      json
// @Param        Authorization  header    string  false  "Bearer JWT token (or _bn_token cookie)"
// @Success      200            {object}  service.GuardianQuotaSummary
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/guardian/quota [get]
func (h *QuotaBillingHandler) GetQuota(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	summary, err := h.svc.GetGuardianQuota(c.UserContext(), guardianID)
	if err != nil {
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(summary)
}

// CreateCheckout handles POST /v1/billing/checkout.
//
// @Summary      Create a Stripe Checkout session for Plus upgrade or minute top-up
// @Description  Creates a Stripe Checkout session for the authenticated Guardian (default plan: plus_60) with FRONTEND_ORIGIN ?checkout=success and ?checkout=cancel return URLs.
// @Tags         Billing
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string                  false  "Bearer JWT token (or _bn_token cookie)"
// @Param        request        body      BillingCheckoutRequest  false  "Plan selection (defaults to plus_60)"
// @Success      200            {object}  service.BillingCheckoutResult
// @Failure      400            {object}  ErrorResponse
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/billing/checkout [post]
func (h *QuotaBillingHandler) CreateCheckout(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	var req BillingCheckoutRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
				Error: "invalid JSON request body",
				Code:  "INVALID_REQUEST",
			})
		}
	}

	res, err := h.svc.CreateCheckoutSession(c.UserContext(), guardianID, req.Plan)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidBillingPlan) {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "INVALID_BILLING_PLAN",
			})
		}
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(res)
}
