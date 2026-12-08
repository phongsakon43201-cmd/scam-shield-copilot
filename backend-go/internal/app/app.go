package app

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"

	_ "scam-shield-copilot/backend-go/docs"
	"scam-shield-copilot/backend-go/internal/handler"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

const defaultFrontendOrigin = "http://localhost:5173"

func sanitizeFrontendOrigins(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultFrontendOrigin
	}
	parts := strings.Split(trimmed, ",")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		if origin == "*" {
			return defaultFrontendOrigin
		}
		cleaned = append(cleaned, origin)
	}
	if len(cleaned) == 0 {
		return defaultFrontendOrigin
	}
	return strings.Join(cleaned, ",")
}

// Config holds dependencies required to wire the Go Fiber application.
type Config struct {
	JWTSecret           []byte
	StripeWebhookSecret []byte
	StripeSecretKey     string
	FrontendOrigin      string
	PilotAdminPhones    string
	NowFn               func() time.Time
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
	OTPRepo             repository.OTPRepository
	OTPSender           repository.OTPSender
	CheckoutCreator     repository.CheckoutSessionCreator
	WaitlistRepo        repository.WaitlistRepository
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

	frontendOrigin := sanitizeFrontendOrigins(cfg.FrontendOrigin)

	otpRepo := cfg.OTPRepo
	if otpRepo == nil {
		otpRepo = repository.NewMemoryOTPRepository(cfg.NowFn)
	}

	otpSender := cfg.OTPSender
	exposeDevOTP := false
	if otpSender == nil {
		otpSender = repository.NewMemoryOTPSender()
		exposeDevOTP = true
	}

	checkoutCreator := cfg.CheckoutCreator
	if checkoutCreator == nil {
		if strings.TrimSpace(cfg.StripeSecretKey) != "" {
			checkoutCreator = repository.NewStripeCheckoutSessionCreator(cfg.StripeSecretKey, nil)
		} else {
			checkoutCreator = repository.NewDevCheckoutSessionCreator()
		}
	}
	devCheckoutEnabled := strings.TrimSpace(cfg.StripeSecretKey) == ""
	if _, isDevCheckoutCreator := checkoutCreator.(*repository.DevCheckoutSessionCreator); !isDevCheckoutCreator {
		devCheckoutEnabled = false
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
	authOTPService := service.NewAuthOTPService(otpRepo, otpSender, guardianRepo, cfg.JWTSecret, exposeDevOTP, cfg.NowFn)
	quotaBillingService := service.NewQuotaBillingService(quotaRepo, guardianRepo, stripeEventRepo, checkoutCreator, frontendOrigin, cfg.NowFn)

	healthHandler := handler.NewHealthHandler()
	phoneHandler := handler.NewGuardianPhoneHandler(phoneService)
	sipHandler := handler.NewSIPHandler(sipService)
	voiceHandler := handler.NewVoiceProfileHandler(voiceService)
	riskSSEHandler := handler.NewRiskSSEHandler(riskService, sseBroker)
	stripeHandler := handler.NewStripeWebhookHandler(stripeService)
	telemetryHandler := handler.NewValidationTelemetryHandler(telemetryService)
	authOTPHandler := handler.NewAuthOTPHandler(authOTPService)
	quotaBillingHandler := handler.NewQuotaBillingHandler(quotaBillingService, devCheckoutEnabled)
	lineProfileHandler := handler.NewGuardianLineProfileHandler(guardianRepo)
	waitlistRepo := cfg.WaitlistRepo
	if waitlistRepo == nil {
		waitlistRepo = repository.NewMemoryWaitlistRepository()
	}
	waitlistHandler := handler.NewWaitlistHandler(service.NewWaitlistService(waitlistRepo, cfg.NowFn))

	fiberApp := fiber.New(fiber.Config{
		AppName: "Scam-Shield Co-Pilot Backend",
	})
	fiberApp.Use(recover.New())
	fiberApp.Use(cors.New(cors.Config{
		AllowOrigins:     frontendOrigin,
		AllowCredentials: true,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
		AllowMethods:     "GET, POST, PUT, DELETE, OPTIONS",
	}))

	// Public healthcheck & Swagger UI
	fiberApp.Get("/health", healthHandler.HealthCheck)
	fiberApp.Get("/swagger/*", swagger.HandlerDefault)

	// v1 API
	v1 := fiberApp.Group("/v1")
	v1.Post("/waitlist", waitlistHandler.Join)

	// Guardian Phone OTP Authentication (public)
	auth := v1.Group("/auth")
	auth.Post("/otp/request", authOTPHandler.RequestOTP)
	auth.Post("/otp/verify", authOTPHandler.VerifyOTP)

	// SIP 3-Way Call Bridge edge guard, utterance scoring & quota endpoints
	sip := v1.Group("/sip")
	sip.Post("/inbound", sipHandler.Inbound)
	sip.Post("/usage", sipHandler.RecordUsage)
	sip.Post("/hangup", sipHandler.Hangup)
	sip.Post("/utterance", riskSSEHandler.IngestUtterance)

	// Stripe payment webhook (HMAC-SHA256 verified + event.id idempotent)
	v1.Post("/webhooks/stripe", stripeHandler.HandleStripeWebhook)
	v1.Get("/billing/dev-checkout", quotaBillingHandler.DevCheckout)

	// Authenticated Guardian API (anti-IDOR via jwtmid)
	jwtMiddleware := middleware.NewJWTMiddleware(cfg.JWTSecret)
	guardian := v1.Group("/guardian", jwtMiddleware)
	guardian.Get("/quota", quotaBillingHandler.GetQuota)
	guardian.Put("/line-profile", lineProfileHandler.BindLineProfile)
	guardian.Post("/seniors/phones", phoneHandler.RegisterPhone)
	guardian.Get("/seniors/phones", phoneHandler.ListPhones)
	guardian.Post("/voice-profile", voiceHandler.CreateVoiceProfile)
	guardian.Delete("/voice-profile", voiceHandler.DeleteVoiceProfile)
	guardian.Get("/alerts/stream", riskSSEHandler.StreamAlerts)
	guardian.Post("/calls/:call_id/feedback", telemetryHandler.RecordCallFeedback)

	// Billing checkout (authenticated)
	billing := v1.Group("/billing", jwtMiddleware)
	billing.Post("/checkout", quotaBillingHandler.CreateCheckout)

	// 14-day B2C validation telemetry summary (authenticated)
	validation := v1.Group("/validation", jwtMiddleware)
	validation.Get("/summary", pilotAdminPhoneGuard(guardianRepo, cfg.PilotAdminPhones), telemetryHandler.GetValidationSummary)

	return fiberApp
}
