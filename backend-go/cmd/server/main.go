package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

// @title           Scam-Shield Co-Pilot API
// @version         0.1.0
// @description     Real-time Thai phone scam screening co-pilot backend (5-layer Go Fiber architecture).
// @BasePath        /
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization
func main() {
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "dev-scam-shield-secret-change-in-prod"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	cfg := app.Config{
		JWTSecret:        []byte(jwtSecret),
		FrontendOrigin:   os.Getenv("FRONTEND_ORIGIN"),
		PilotAdminPhones: os.Getenv("PILOT_ADMIN_PHONES"),
		StripeSecretKey:  os.Getenv("STRIPE_SECRET_KEY"),
	}
	memoryWaitlist := repository.NewMemoryWaitlistRepository()
	cfg.WaitlistRepo = memoryWaitlist

	if stripeSecret := os.Getenv("STRIPE_WEBHOOK_SECRET"); stripeSecret != "" {
		cfg.StripeWebhookSecret = []byte(stripeSecret)
	}

	if aiFastAPIURL := os.Getenv("AI_FASTAPI_URL"); aiFastAPIURL != "" {
		if !strings.HasPrefix(aiFastAPIURL, "http://") && !strings.HasPrefix(aiFastAPIURL, "https://") {
			aiFastAPIURL = "http://" + aiFastAPIURL
		}
		cfg.AIScorer = repository.NewHTTPFastAPIScorer(aiFastAPIURL, nil)
		cfg.AISynthesizer = repository.NewHTTPFastAPISynthesizer(aiFastAPIURL, nil)
		log.Printf("Wired HTTPFastAPIScorer and HTTPFastAPISynthesizer to %s", aiFastAPIURL)
	}

	if mongoURI := os.Getenv("MONGO_URI"); mongoURI != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
		cancel()
		if err != nil {
			log.Fatalf("failed to connect to MongoDB: %v", err)
		}
		defer func() {
			discCtx, discCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer discCancel()
			_ = client.Disconnect(discCtx)
		}()

		storeCtx, storeCancel := context.WithTimeout(context.Background(), 10*time.Second)
		coll := client.Database("scam_shield").Collection("phone_bindings")
		store, err := repository.NewMongoDriverPhoneStore(storeCtx, coll)
		storeCancel()
		if err != nil {
			log.Fatalf("failed to initialize MongoDriverPhoneStore: %v", err)
		}
		cfg.PhoneRepo = repository.NewMongoPhoneBindingAdapter(store)
		db := client.Database("scam_shield")
		waitlistCtx, waitlistCancel := context.WithTimeout(context.Background(), 5*time.Second)
		mongoWaitlist, waitlistErr := repository.NewMongoWaitlistRepository(waitlistCtx, db.Collection("waitlist"))
		waitlistCancel()
		if waitlistErr != nil {
			log.Printf("MongoDB waitlist unavailable; using memory fallback: %v", waitlistErr)
		} else {
			cfg.WaitlistRepo = repository.NewFallbackWaitlistRepository(mongoWaitlist, memoryWaitlist)
		}
		indexCtx, indexCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err = db.Collection("guardians").Indexes().CreateOne(indexCtx, mongo.IndexModel{Keys: bson.D{{Key: "phone_e164", Value: 1}}, Options: options.Index().SetUnique(true)})
		if err == nil {
			_, err = db.Collection("voice_profiles").Indexes().CreateOne(indexCtx, mongo.IndexModel{Keys: bson.D{{Key: "guardian_id", Value: 1}}, Options: options.Index().SetUnique(true)})
		}
		if err == nil {
			_, err = db.Collection("fair_use_quotas").Indexes().CreateOne(indexCtx, mongo.IndexModel{Keys: bson.D{{Key: "guardian_id", Value: 1}, {Key: "month_key", Value: 1}}, Options: options.Index().SetUnique(true)})
		}
		indexCancel()
		if err != nil {
			log.Fatalf("failed to create MongoDB indexes: %v", err)
		}
		cfg.GuardianRepo = repository.NewMongoGuardianRepository(db.Collection("guardians"))
		cfg.VoiceProfileRepo = repository.NewMongoVoiceProfileRepository(db.Collection("voice_profiles"))
		cfg.CallRepo = repository.NewMongoScreenedCallRepository(db.Collection("screened_calls"))
		cfg.StripeEventRepo = repository.NewMongoStripeEventRepository(db.Collection("stripe_events"))
		cfg.OTPRepo = repository.NewMongoOTPRepository(db.Collection("otp_challenges"))
		cfg.QuotaRepo = repository.NewMongoFairUseQuotaRepository(db.Collection("fair_use_quotas"))
		log.Printf("Wired MongoPhoneBindingAdapter")
	} else {
		cfg.PhoneRepo = repository.NewMemoryPhoneBindingRepository()
	}

	var redisStrings repository.RedisStringClient
	if redisAddr := os.Getenv("REDIS_ADDR"); redisAddr != "" {
		rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
		pingCtx, pingCancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := rdb.Ping(pingCtx).Err()
		pingCancel()
		if err != nil {
			log.Fatalf("failed to ping Redis at %s: %v", redisAddr, err)
		}
		defer func() { _ = rdb.Close() }()
		cfg.CallerCache = repository.NewRedisCallerIDAdapter(repository.NewGoRedisStringClient(rdb))
		redisStrings = repository.NewGoRedisStringClient(rdb)
		if cfg.GuardianRepo != nil {
			cfg.GuardianRepo = repository.NewRedisGuardianRepository(redisStrings, cfg.GuardianRepo)
		}
		if cfg.VoiceProfileRepo != nil {
			cfg.VoiceProfileRepo = repository.NewRedisVoiceProfileRepository(redisStrings, cfg.VoiceProfileRepo)
		}
		cfg.VoiceProfileCache = repository.NewRedisVoiceProfileCache(redisStrings)
		cfg.CooldownStore = repository.NewRedisCooldownStore(rdb)
		quotaFallback := cfg.QuotaRepo
		if quotaFallback == nil {
			quotaFallback = repository.NewMemoryFairUseQuotaRepository()
		}
		cfg.QuotaRepo = repository.NewRedisFairUseQuotaRepository(redisStrings, quotaFallback)
		otpFallback := cfg.OTPRepo
		if otpFallback == nil {
			otpFallback = repository.NewMemoryOTPRepository(nil)
		}
		cfg.OTPRepo = repository.NewRedisOTPRepository(redisStrings, otpFallback)
		log.Printf("Wired RedisCallerIDAdapter at %s", redisAddr)
	} else {
		cfg.CallerCache = repository.NewMemoryCallerIDCache()
	}

	awsEndpoint := os.Getenv("AWS_ENDPOINT_URL")
	if bucket := os.Getenv("AWS_S3_BUCKET"); bucket != "" {
		awsCfg, err := repository.NewAWSConfig(rootCtx, os.Getenv("AWS_REGION"), awsEndpoint)
		if err != nil {
			log.Fatalf("failed to configure AWS: %v", err)
		}
		s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) { o.UsePathStyle = true })
		cfg.ObjectStorage = repository.NewAWSS3ObjectStorage(s3Client, bucket)
		log.Printf("Wired AWS S3 object storage")
	}

	queueURL := os.Getenv("AWS_SQS_QUEUE_URL")
	if queueURL != "" {
		awsCfg, err := repository.NewAWSConfig(rootCtx, os.Getenv("AWS_REGION"), awsEndpoint)
		if err != nil {
			log.Fatalf("failed to configure AWS SQS: %v", err)
		}
		sqsClient := sqs.NewFromConfig(awsCfg)
		cfg.AlertQueue = repository.NewAWSSQSAlertQueue(sqsClient, queueURL)
		lineClient := repository.NewLinePushClient(os.Getenv("LINE_CHANNEL_ACCESS_TOKEN"), os.Getenv("LINE_API_BASE_URL"), nil)
		guardianRepo := cfg.GuardianRepo
		if guardianRepo == nil {
			guardianRepo = repository.NewMemoryGuardianRepository()
		}
		delivery := service.NewAlertDeliveryService(guardianRepo, lineClient, redisStrings)
		worker := repository.NewSQSAlertWorker(sqsClient, queueURL, delivery)
		go func() {
			if err := worker.Run(rootCtx); err != nil {
				log.Printf("alert worker stopped: %v", err)
			}
		}()
		log.Printf("Started SQS alert worker")
	}

	fiberApp := app.NewApp(cfg)

	log.Printf("Scam-Shield Co-Pilot Go Fiber server listening on :%s", port)
	serverErr := make(chan error, 1)
	go func() { serverErr <- fiberApp.Listen(":" + port) }()
	select {
	case err := <-serverErr:
		if err != nil {
			log.Fatalf("server exited with error: %v", err)
		}
	case <-rootCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := fiberApp.ShutdownWithContext(shutdownCtx); err != nil {
			log.Printf("server shutdown error: %v", err)
		}
	}
}
