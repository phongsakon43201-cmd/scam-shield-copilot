package handler

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/repository"
)

type GuardianLineProfileRequest struct {
	LineUserID string `json:"line_user_id" example:"U1234567890abcdef"`
}

type GuardianLineProfileHandler struct {
	guardians repository.GuardianRepository
}

func NewGuardianLineProfileHandler(guardians repository.GuardianRepository) *GuardianLineProfileHandler {
	return &GuardianLineProfileHandler{guardians: guardians}
}

// BindLineProfile binds the authenticated Guardian's LINE recipient identifier.
// @Summary Bind Guardian LINE profile
// @Tags Guardian
// @Accept json
// @Produce json
// @Param Authorization header string true "Bearer JWT token"
// @Param request body GuardianLineProfileRequest true "LINE profile binding"
// @Success 200 {object} domain.Guardian
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /v1/guardian/line-profile [put]
func (h *GuardianLineProfileHandler) BindLineProfile(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{Error: domain.ErrUnauthorized.Error(), Code: "UNAUTHORIZED"})
	}
	var req GuardianLineProfileRequest
	if err := c.BodyParser(&req); err != nil || strings.TrimSpace(req.LineUserID) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "line_user_id is required", Code: "INVALID_REQUEST"})
	}
	lineUserID := strings.TrimSpace(req.LineUserID)
	if err := h.guardians.UpdateLineUserID(c.UserContext(), guardianID, lineUserID); err != nil {
		return mapDomainError(c, err)
	}
	guardian, err := h.guardians.GetByID(c.UserContext(), guardianID)
	if err != nil {
		return mapDomainError(c, err)
	}
	return c.JSON(guardian)
}
