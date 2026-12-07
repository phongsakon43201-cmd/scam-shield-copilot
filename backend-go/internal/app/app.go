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
	JWTSecret         []byte
	PhoneRepo         repository.PhoneBindingRepository
	CallerCache       repository.CallerIDCache
	QuotaRepo         repository.FairUseQuotaRepository
	CallRepo          repository.ScreenedCallRepository
	AlertQueue        repository.AlertQueue
	VoiceProfileRepo  repository.VoiceProfileRepository
	VoiceProfileCache repository.VoiceProfileCache
	ObjectStorage     repository.ObjectStorage
	AISynthesizer     repository.AISynthesizer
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

	quotaRepo := cfg.QuotaRepo
	if quotaRepo == nil {
		quotaRepo = repository.NewMemoryFairUseQuotaRepository()
	}

	callRepo := cfg.CallRepo
	if callRepo == nil {
		callRepo = repository.NewMemoryScreenedCallRepository()
	}

	alertQueue := cfg.AlertQueue
	if alertQueue == nil {
		alertQueue = repository.NewMemoryAlertQueue()
	}

	voiceProfileRepo := cfg.VoiceProfileRepo
	if voiceProfileRepo == nil {
		voiceProfileRepo = repository.NewMemoryVoiceProfileRepository()
	}

	voiceProfileCache := cfg.VoiceProfileCache
	if voiceProfileCache == nil {
		voiceProfileCache = repository.NewMemoryVoiceProfileCache()
	}

	objectStorage := cfg.ObjectStorage
	if objectStorage == nil {
		objectStorage = repository.NewMemoryObjectStorage()
	}

	aiSynthesizer := cfg.AISynthesizer
	if aiSynthesizer == nil {
		aiSynthesizer = repository.NewStubAISynthesizer(nil)
	}

	phoneService := service.NewGuardianPhoneService(phoneRepo, callerCache)
	sipService := service.NewSIPQuotaService(phoneService, quotaRepo, callRepo, alertQueue)
	voiceService := service.NewVoiceProfileService(voiceProfileRepo, voiceProfileCache, objectStorage, aiSynthesizer)

	healthHandler := handler.NewHealthHandler()
	phoneHandler := handler.NewGuardianPhoneHandler(phoneService)
	sipHandler := handler.NewSIPHandler(sipService)
	voiceHandler := handler.NewVoiceProfileHandler(voiceService)

	fiberApp := fiber.New(fiber.Config{
		AppName: "Scam-Shield Co-Pilot Backend",
	})
	fiberApp.Use(recover.New())

	// Public healthcheck
	fiberApp.Get("/health", healthHandler.HealthCheck)

	// v1 API
	v1 := fiberApp.Group("/v1")

	// SIP 3-Way Call Bridge edge guard & quota endpoints
	sip := v1.Group("/sip")
	sip.Post("/inbound", sipHandler.Inbound)
	sip.Post("/usage", sipHandler.RecordUsage)
	sip.Post("/hangup", sipHandler.Hangup)

	// Authenticated Guardian API (anti-IDOR via jwtmid)
	guardian := v1.Group("/guardian", middleware.NewJWTMiddleware(cfg.JWTSecret))
	guardian.Post("/seniors/phones", phoneHandler.RegisterPhone)
	guardian.Get("/seniors/phones", phoneHandler.ListPhones)
	guardian.Post("/voice-profile", voiceHandler.CreateVoiceProfile)
	guardian.Delete("/voice-profile", voiceHandler.DeleteVoiceProfile)

	return fiberApp
}
