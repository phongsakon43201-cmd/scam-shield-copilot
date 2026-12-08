package app

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

func pilotAdminPhoneGuard(guardians repository.GuardianRepository, rawAllowlist string) fiber.Handler {
	if strings.TrimSpace(rawAllowlist) == "" {
		return func(c *fiber.Ctx) error { return c.Next() }
	}
	allowlist := make(map[string]struct{})
	for _, rawPhone := range strings.Split(rawAllowlist, ",") {
		phone, err := service.NormalizeThaiE164(strings.TrimSpace(rawPhone))
		if err == nil {
			allowlist[phone] = struct{}{}
		}
	}
	return func(c *fiber.Ctx) error {
		guardianID, ok := middleware.GuardianIDFromLocals(c)
		if !ok || guardians == nil {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"code": "PILOT_ADMIN_REQUIRED", "message": "pilot administrator access is required"})
		}
		guardian, err := guardians.GetByID(c.UserContext(), guardianID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"code": "PILOT_ADMIN_REQUIRED", "message": "pilot administrator access is required"})
			}
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"code": "PILOT_ADMIN_LOOKUP_FAILED", "message": "could not verify pilot administrator access"})
		}
		phone, err := service.NormalizeThaiE164(guardian.PhoneE164)
		if err != nil {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"code": "PILOT_ADMIN_REQUIRED", "message": "pilot administrator access is required"})
		}
		if _, ok := allowlist[phone]; !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"code": "PILOT_ADMIN_REQUIRED", "message": "pilot administrator access is required"})
		}
		return c.Next()
	}
}
