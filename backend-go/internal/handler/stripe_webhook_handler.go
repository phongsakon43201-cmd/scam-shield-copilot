package handler

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/service"
)

// StripeWebhookHandler exposes Stripe payment webhook processing with idempotency.
type StripeWebhookHandler struct {
	svc *service.StripeWebhookService
}

// NewStripeWebhookHandler constructs a StripeWebhookHandler.
func NewStripeWebhookHandler(svc *service.StripeWebhookService) *StripeWebhookHandler {
	return &StripeWebhookHandler{svc: svc}
}

// HandleStripeWebhook handles POST /v1/webhooks/stripe.
//
// @Summary      Process Stripe billing webhook idempotently
// @Description  Verifies Stripe HMAC-SHA256 signature and records event.id uniquely before crediting FairUseQuota (Plus 60-minute plan or minute top-up) and marking the Guardian as RealPaidConverted. Duplicate deliveries return 200 without double-crediting.
// @Tags         Billing
// @Accept       json
// @Produce      json
// @Param        Stripe-Signature  header    string  true  "Stripe HMAC-SHA256 webhook signature"
// @Param        payload           body      object  true  "Stripe webhook JSON event payload"
// @Success      200               {object}  service.StripeWebhookResult
// @Failure      400               {object}  ErrorResponse
// @Failure      401               {object}  ErrorResponse
// @Failure      500               {object}  ErrorResponse
// @Router       /v1/webhooks/stripe [post]
func (h *StripeWebhookHandler) HandleStripeWebhook(c *fiber.Ctx) error {
	sigHeader := strings.TrimSpace(c.Get("Stripe-Signature"))
	if sigHeader == "" {
		sigHeader = strings.TrimSpace(c.Get("X-Stripe-Signature"))
	}

	result, err := h.svc.HandleWebhook(c.UserContext(), c.Body(), sigHeader)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidStripeSignature) {
			return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "INVALID_STRIPE_SIGNATURE",
			})
		}
		if errors.Is(err, domain.ErrInvalidWebhookPayload) {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "INVALID_WEBHOOK_PAYLOAD",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "WEBHOOK_PROCESSING_FAILED",
		})
	}

	return c.Status(fiber.StatusOK).JSON(result)
}
