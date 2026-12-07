package app

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"

	_ "scam-shield-copilot/backend-go/docs"
	"scam-shield-copilot/backend-go/internal/handler"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

// Config holds dependencies required to wire the Go Fiber application.
type Config struct {
	JWTSecret           []byte
	StripeWebhookSecret []byte
	PhoneRepo           repository.PhoneBindingRepository
	CallerCache         repository.CallerIDCache
	QuotaRepo           repository.FairUseQuotaRepository
	CallRepo            repository.ScreenedCallRepository
	AlertQueue          repository.AlertQueue
	VoiceProfileRepo    repository.VoiceProfileRepository
	VoiceProfileCache   repository.VoiceProfileCache
	ObjectStorage       repository.ObjectStorage
	AISynthesizer       repository.AISynthesizer
	AIScorer            repository.AIScorer
	CooldownStore       repository.CooldownStore
	SSEBroker           *sse.Broker
	StripeEventRepo     repository.StripeEventRepository
	GuardianRepo        repository.GuardianRepository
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

	aiScorer := cfg.AIScorer
	if aiScorer == nil {
		aiScorer = repository.NewStubAIScorer()
	}

	cooldownStore := cfg.CooldownStore
	if cooldownStore == nil {
		cooldownStore = repository.NewMemoryCooldownStore(nil)
	}

	sseBroker := cfg.SSEBroker
	if sseBroker == nil {
		sseBroker = sse.NewBroker()
	}

	stripeEventRepo := cfg.StripeEventRepo
	if stripeEventRepo == nil {
		stripeEventRepo = repository.NewMemoryStripeEventRepository()
	}

	guardianRepo := cfg.GuardianRepo
	if guardianRepo == nil {
		guardianRepo = repository.NewMemoryGuardianRepository()
	}

	stripeSecret := cfg.StripeWebhookSecret
	if len(stripeSecret) == 0 {
		stripeSecret = []byte("whsec_dev_scam_shield_secret")
	}

	phoneService := service.NewGuardianPhoneService(phoneRepo, callerCache)
	sipService := service.NewSIPQuotaService(phoneService, quotaRepo, callRepo, alertQueue)
	voiceService := service.NewVoiceProfileService(voiceProfileRepo, voiceProfileCache, objectStorage, aiSynthesizer)
	riskService := service.NewRiskScreeningService(
		callRepo,
		sipService,
		aiScorer,
		cooldownStore,
		voiceProfileCache,
		voiceProfileRepo,
		alertQueue,
		sseBroker,
	)
	stripeService := service.NewStripeWebhookService(stripeSecret, stripeEventRepo, quotaRepo, guardianRepo)
	telemetryService := service.NewValidationTelemetryService(phoneRepo, callRepo, guardianRepo)

	healthHandler := handler.NewHealthHandler()
	phoneHandler := handler.NewGuardianPhoneHandler(phoneService)
	sipHandler := handler.NewSIPHandler(sipService)
	voiceHandler := handler.NewVoiceProfileHandler(voiceService)
	riskSSEHandler := handler.NewRiskSSEHandler(riskService, sseBroker)
	stripeHandler := handler.NewStripeWebhookHandler(stripeService)
	telemetryHandler := handler.NewValidationTelemetryHandler(telemetryService)

	fiberApp := fiber.New(fiber.Config{
		AppName: "Scam-Shield Co-Pilot Backend",
	})
	fiberApp.Use(recover.New())

	// Public healthcheck & Swagger UI
	fiberApp.Get("/health", healthHandler.HealthCheck)
	fiberApp.Get("/swagger/*", swagger.HandlerDefault)

	// v1 API
	v1 := fiberApp.Group("/v1")

	// SIP 3-Way Call Bridge edge guard, utterance scoring & quota endpoints
	sip := v1.Group("/sip")
	sip.Post("/inbound", sipHandler.Inbound)
	sip.Post("/usage", sipHandler.RecordUsage)
	sip.Post("/hangup", sipHandler.Hangup)
	sip.Post("/utterance", riskSSEHandler.IngestUtterance)

	// Stripe payment webhook (HMAC-SHA256 verified + event.id idempotent)
	v1.Post("/webhooks/stripe", stripeHandler.HandleStripeWebhook)

	// Authenticated Guardian API (anti-IDOR via jwtmid)
	jwtMiddleware := middleware.NewJWTMiddleware(cfg.JWTSecret)
	guardian := v1.Group("/guardian", jwtMiddleware)
	guardian.Post("/seniors/phones", phoneHandler.RegisterPhone)
	guardian.Get("/seniors/phones", phoneHandler.ListPhones)
	guardian.Post("/voice-profile", voiceHandler.CreateVoiceProfile)
	guardian.Delete("/voice-profile", voiceHandler.DeleteVoiceProfile)
	guardian.Get("/alerts/stream", riskSSEHandler.StreamAlerts)
	guardian.Post("/calls/:call_id/feedback", telemetryHandler.RecordCallFeedback)

	// 14-day B2C validation telemetry summary (authenticated)
	validation := v1.Group("/validation", jwtMiddleware)
	validation.Get("/summary", telemetryHandler.GetValidationSummary)

	return fiberApp
}
