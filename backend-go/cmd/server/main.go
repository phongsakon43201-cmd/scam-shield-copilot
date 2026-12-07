package main

import (
	"log"
	"os"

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

	fiberApp := app.NewApp(app.Config{
		JWTSecret:   []byte(jwtSecret),
		PhoneRepo:   repository.NewMemoryPhoneBindingRepository(),
		CallerCache: repository.NewMemoryCallerIDCache(),
	})

	log.Printf("Scam-Shield Co-Pilot Go Fiber server listening on :%s", port)
	if err := fiberApp.Listen(":" + port); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}
