package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/repository"
)

// @title           Scam-Shield Co-Pilot API
// @version         0.1.0
// @description     Real-time Thai phone scam screening co-pilot backend (5-layer Go Fiber architecture).
// @BasePath        /
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization
func main() {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "dev-scam-shield-secret-change-in-prod"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	cfg := app.Config{
		JWTSecret:       []byte(jwtSecret),
		FrontendOrigin:  os.Getenv("FRONTEND_ORIGIN"),
		StripeSecretKey: os.Getenv("STRIPE_SECRET_KEY"),
	}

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
		log.Printf("Wired MongoPhoneBindingAdapter")
	} else {
		cfg.PhoneRepo = repository.NewMemoryPhoneBindingRepository()
	}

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
		log.Printf("Wired RedisCallerIDAdapter at %s", redisAddr)
	} else {
		cfg.CallerCache = repository.NewMemoryCallerIDCache()
	}

	fiberApp := app.NewApp(cfg)

	log.Printf("Scam-Shield Co-Pilot Go Fiber server listening on :%s", port)
	if err := fiberApp.Listen(":" + port); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}
