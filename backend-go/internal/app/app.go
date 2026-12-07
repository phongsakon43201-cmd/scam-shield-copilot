package app

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"scam-shield-copilot/backend-go/internal/handler"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

// Config holds dependencies required to wire the Go Fiber application.
type Config struct {
	JWTSecret   []byte
	PhoneRepo   repository.PhoneBindingRepository
	CallerCache repository.CallerIDCache
}

// NewApp constructs and wires the 5-layer Go Fiber application for both cmd/server and app.Test().
func NewApp(cfg Config) *fiber.App {
	phoneRepo := cfg.PhoneRepo
	if phoneRepo == nil {
		phoneRepo = repository.NewMemoryPhoneBindingRepository()
	}

	callerCache := cfg.CallerCache
	if callerCache == nil {
		callerCache = repository.NewMemoryCallerIDCache()
	}

	phoneService := service.NewGuardianPhoneService(phoneRepo, callerCache)

	healthHandler := handler.NewHealthHandler()
	phoneHandler := handler.NewGuardianPhoneHandler(phoneService)

	fiberApp := fiber.New(fiber.Config{
		AppName: "Scam-Shield Co-Pilot Backend",
	})
	fiberApp.Use(recover.New())

	// Public healthcheck
	fiberApp.Get("/health", healthHandler.HealthCheck)

	// Authenticated Guardian API (v1)
	v1 := fiberApp.Group("/v1")
	guardian := v1.Group("/guardian", middleware.NewJWTMiddleware(cfg.JWTSecret))
	guardian.Post("/seniors/phones", phoneHandler.RegisterPhone)
	guardian.Get("/seniors/phones", phoneHandler.ListPhones)

	return fiberApp
}
