package handler

import "github.com/gofiber/fiber/v2"

// HealthResponse represents the healthcheck payload.
type HealthResponse struct {
	Status  string `json:"status" example:"ok"`
	Service string `json:"service" example:"scam-shield-copilot-backend"`
}

// HealthHandler serves healthcheck endpoints.
type HealthHandler struct{}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

// HealthCheck handles GET /health.
//
// @Summary      Service healthcheck
// @Description  Returns service liveness status for load balancers and smoke tests
// @Tags         Health
// @Accept       json
// @Produce      json
// @Param        X-Request-ID  header    string  false  "Optional request trace ID"
// @Success      200           {object}  HealthResponse
// @Failure      500           {object}  ErrorResponse
// @Router       /health [get]
func (h *HealthHandler) HealthCheck(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(HealthResponse{
		Status:  "ok",
		Service: "scam-shield-copilot-backend",
	})
}
