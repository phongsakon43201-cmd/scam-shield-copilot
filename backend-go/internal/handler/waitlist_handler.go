package handler

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/service"
)

type WaitlistRequest struct {
	ContactType  string `json:"contact_type" example:"phone"`
	ContactValue string `json:"contact_value" example:"0812345678"`
	Note         string `json:"note,omitempty" example:"I would like to join the pilot"`
}

type WaitlistErrorResponse struct {
	Code    string `json:"code" example:"INVALID_CONTACT"`
	Message string `json:"message" example:"contact is invalid"`
}

type WaitlistHandler struct{ svc *service.WaitlistService }

func NewWaitlistHandler(svc *service.WaitlistService) *WaitlistHandler {
	return &WaitlistHandler{svc: svc}
}

// Join handles POST /v1/waitlist.
//
// @Summary      Join the validation pilot waitlist
// @Description  Accepts Thai mobile phone, LINE ID, or email contacts. Repeated normalized contacts are idempotent; requests are rate-limited by IP and contact.
// @Tags         Waitlist
// @Accept       json
// @Produce      json
// @Param        request body WaitlistRequest true "Waitlist contact"
// @Success      201 {object} service.WaitlistJoinResult
// @Success      200 {object} service.WaitlistJoinResult "Contact already exists"
// @Failure      400 {object} WaitlistErrorResponse
// @Failure      429 {object} WaitlistErrorResponse
// @Failure      500 {object} WaitlistErrorResponse
// @Router       /v1/waitlist [post]
func (h *WaitlistHandler) Join(c *fiber.Ctx) error {
	var req WaitlistRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(WaitlistErrorResponse{Code: "INVALID_REQUEST", Message: "invalid JSON request body"})
	}
	result, err := h.svc.Join(c.UserContext(), req.ContactType, req.ContactValue, req.Note, c.IP())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidWaitlistContact):
			return c.Status(fiber.StatusBadRequest).JSON(WaitlistErrorResponse{Code: "INVALID_CONTACT", Message: "contact type or value is invalid"})
		case errors.Is(err, service.ErrWaitlistRateLimited):
			return c.Status(fiber.StatusTooManyRequests).JSON(WaitlistErrorResponse{Code: "RATE_LIMITED", Message: "too many waitlist submissions"})
		default:
			return c.Status(fiber.StatusInternalServerError).JSON(WaitlistErrorResponse{Code: "INTERNAL_SERVER_ERROR", Message: "failed to save waitlist contact"})
		}
	}
	if result.Duplicate {
		return c.Status(fiber.StatusOK).JSON(result)
	}
	return c.Status(fiber.StatusCreated).JSON(result)
}
