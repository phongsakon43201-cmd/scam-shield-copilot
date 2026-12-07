package handler

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/service"
)

// ErrorResponse represents a standardized API error payload.
type ErrorResponse struct {
	Error string `json:"error" example:"invalid phone number format"`
	Code  string `json:"code" example:"INVALID_PHONE_NUMBER"`
}

// RegisterSeniorPhoneRequest is the JSON body for POST /v1/guardian/seniors/phones.
type RegisterSeniorPhoneRequest struct {
	GuardianID  string `json:"guardian_id,omitempty" example:"guardian-123"`
	PhoneNumber string `json:"phone_number" example:"0812345678"`
	SeniorName  string `json:"senior_name" example:"คุณแม่สมศรี"`
	Label       string `json:"label,omitempty" example:"mobile"`
}

// PhoneBindingResponse represents a registered ProtectedSenior E.164 phone binding.
type PhoneBindingResponse struct {
	ID         string    `json:"id" example:"b8d19c16-7e10-4f9e-8d2e-9b2a7d9d1c2e"`
	GuardianID string    `json:"guardian_id" example:"guardian-123"`
	SeniorName string    `json:"senior_name" example:"คุณแม่สมศรี"`
	PhoneE164  string    `json:"phone_e164" example:"+66812345678"`
	Label      string    `json:"label,omitempty" example:"mobile"`
	CreatedAt  time.Time `json:"created_at"`
}

// ListSeniorPhonesResponse represents the Guardian household's registered ProtectedSenior phones.
type ListSeniorPhonesResponse struct {
	GuardianID string                 `json:"guardian_id" example:"guardian-123"`
	MaxPhones  int                    `json:"max_phones" example:"2"`
	Count      int                    `json:"count" example:"1"`
	Phones     []PhoneBindingResponse `json:"phones"`
}

// GuardianPhoneHandler exposes HTTP endpoints for ProtectedSenior phone registration.
type GuardianPhoneHandler struct {
	svc *service.GuardianPhoneService
}

// NewGuardianPhoneHandler constructs a GuardianPhoneHandler.
func NewGuardianPhoneHandler(svc *service.GuardianPhoneService) *GuardianPhoneHandler {
	return &GuardianPhoneHandler{svc: svc}
}

// RegisterPhone handles POST /v1/guardian/seniors/phones.
//
// @Summary      Register a ProtectedSenior phone number
// @Description  Normalizes a Thai or E.164 phone number, enforces max 2 numbers per Guardian household and 1:1 global uniqueness, and populates Redis Cache-Aside (caller_id -> guardian_id).
// @Tags         Guardian
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string                      false  "Bearer JWT token (or _bn_token cookie)"
// @Param        request        body      RegisterSeniorPhoneRequest  true   "ProtectedSenior phone registration payload"
// @Success      201            {object}  PhoneBindingResponse
// @Failure      400            {object}  ErrorResponse
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      409            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/guardian/seniors/phones [post]
func (h *GuardianPhoneHandler) RegisterPhone(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	var req RegisterSeniorPhoneRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid JSON request body",
			Code:  "INVALID_REQUEST",
		})
	}

	// Anti-IDOR check on optional guardian_id field in request body.
	if bodyGuardian := strings.TrimSpace(req.GuardianID); bodyGuardian != "" && bodyGuardian != guardianID {
		return c.Status(fiber.StatusForbidden).JSON(ErrorResponse{
			Error: domain.ErrForbiddenHousehold.Error(),
			Code:  "FORBIDDEN_HOUSEHOLD",
		})
	}

	binding, err := h.svc.RegisterPhone(c.UserContext(), service.RegisterPhoneInput{
		GuardianID:  guardianID,
		PhoneNumber: req.PhoneNumber,
		SeniorName:  req.SeniorName,
		Label:       req.Label,
	})
	if err != nil {
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(toPhoneBindingResponse(*binding))
}

// ListPhones handles GET /v1/guardian/seniors/phones.
//
// @Summary      List ProtectedSenior phone numbers for authenticated Guardian
// @Description  Returns all E.164 phone numbers registered under the authenticated Guardian's household (max 2).
// @Tags         Guardian
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string  false  "Bearer JWT token (or _bn_token cookie)"
// @Success      200            {object}  ListSeniorPhonesResponse
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/guardian/seniors/phones [get]
func (h *GuardianPhoneHandler) ListPhones(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	bindings, err := h.svc.ListPhones(c.UserContext(), guardianID)
	if err != nil {
		return mapDomainError(c, err)
	}

	phones := make([]PhoneBindingResponse, 0, len(bindings))
	for _, b := range bindings {
		phones = append(phones, toPhoneBindingResponse(b))
	}

	return c.Status(fiber.StatusOK).JSON(ListSeniorPhonesResponse{
		GuardianID: guardianID,
		MaxPhones:  service.MaxPhonesPerHousehold,
		Count:      len(phones),
		Phones:     phones,
	})
}

func toPhoneBindingResponse(b domain.PhoneBinding) PhoneBindingResponse {
	return PhoneBindingResponse{
		ID:         b.ID,
		GuardianID: b.GuardianID,
		SeniorName: b.SeniorName,
		PhoneE164:  b.PhoneE164,
		Label:      b.Label,
		CreatedAt:  b.CreatedAt,
	}
}

func mapDomainError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "UNAUTHORIZED",
		})
	case errors.Is(err, domain.ErrForbiddenHousehold):
		return c.Status(fiber.StatusForbidden).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "FORBIDDEN_HOUSEHOLD",
		})
	case errors.Is(err, domain.ErrInvalidPhoneNumber):
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "INVALID_PHONE_NUMBER",
		})
	case errors.Is(err, domain.ErrHouseholdPhoneLimitReached):
		return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "HOUSEHOLD_PHONE_LIMIT_REACHED",
		})
	case errors.Is(err, domain.ErrPhoneAlreadyBound):
		return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "PHONE_ALREADY_BOUND",
		})
	case errors.Is(err, domain.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(ErrorResponse{
			Error: err.Error(),
			Code:  "NOT_FOUND",
		})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(ErrorResponse{
			Error: "internal server error",
			Code:  "INTERNAL_SERVER_ERROR",
		})
	}
}
