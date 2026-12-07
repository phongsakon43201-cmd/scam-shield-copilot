package handler

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/service"
)

// OTPRequestPayload is the JSON body for POST /v1/auth/otp/request.
type OTPRequestPayload struct {
	Phone string `json:"phone" example:"0812345678"`
}

// OTPVerifyPayload is the JSON body for POST /v1/auth/otp/verify.
type OTPVerifyPayload struct {
	Phone string `json:"phone" example:"0812345678"`
	OTP   string `json:"otp" example:"123456"`
}

// OTPErrorResponse represents an OTP authentication error payload.
type OTPErrorResponse struct {
	ErrorCode     string `json:"error_code" example:"OTP_COOLDOWN"`
	Message       string `json:"message" example:"please wait 45 seconds before requesting another OTP"`
	RetryAfterSec int    `json:"retry_after_sec,omitempty" example:"45"`
}

// AuthOTPHandler exposes HTTP endpoints for Guardian phone OTP sign-in.
type AuthOTPHandler struct {
	svc *service.AuthOTPService
}

// NewAuthOTPHandler constructs an AuthOTPHandler.
func NewAuthOTPHandler(svc *service.AuthOTPService) *AuthOTPHandler {
	return &AuthOTPHandler{svc: svc}
}

// RequestOTP handles POST /v1/auth/otp/request.
//
// @Summary      Request a 6-digit phone OTP for Guardian login
// @Description  Normalizes a Thai or E.164 phone number, issues a 6-digit OTP with 5-minute TTL, and enforces a 60-second resend cooldown per phone.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      OTPRequestPayload         true  "Phone number for OTP delivery"
// @Success      200      {object}  service.RequestOTPResult
// @Failure      400      {object}  OTPErrorResponse
// @Failure      429      {object}  OTPErrorResponse
// @Failure      500      {object}  OTPErrorResponse
// @Router       /v1/auth/otp/request [post]
func (h *AuthOTPHandler) RequestOTP(c *fiber.Ctx) error {
	var req OTPRequestPayload
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(OTPErrorResponse{
			ErrorCode: "INVALID_REQUEST",
			Message:   "invalid JSON request body",
		})
	}

	res, err := h.svc.RequestOTP(c.UserContext(), req.Phone)
	if err != nil {
		var cooldownErr *service.OTPCooldownError
		if errors.As(err, &cooldownErr) {
			return c.Status(fiber.StatusTooManyRequests).JSON(OTPErrorResponse{
				ErrorCode:     "OTP_COOLDOWN",
				Message:       cooldownErr.Error(),
				RetryAfterSec: cooldownErr.RetryAfterSec,
			})
		}
		if errors.Is(err, domain.ErrInvalidPhoneNumber) {
			return c.Status(fiber.StatusBadRequest).JSON(OTPErrorResponse{
				ErrorCode: "INVALID_PHONE_NUMBER",
				Message:   err.Error(),
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(OTPErrorResponse{
			ErrorCode: "INTERNAL_SERVER_ERROR",
			Message:   "failed to issue OTP",
		})
	}

	return c.Status(fiber.StatusOK).JSON(res)
}

// VerifyOTP handles POST /v1/auth/otp/verify.
//
// @Summary      Verify a 6-digit phone OTP and issue Guardian session JWT + cookie
// @Description  Verifies the OTP using constant-time comparison with max 5 failed attempts per challenge. On success, creates/loads the Guardian, signs an HS256 JWT, sets HTTP-only SameSite=Lax cookie _bn_token (MaxAge=86400), and returns { token, guardian }.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      OTPVerifyPayload         true  "Phone number and 6-digit OTP code"
// @Success      200      {object}  service.VerifyOTPResult
// @Failure      400      {object}  OTPErrorResponse
// @Failure      401      {object}  OTPErrorResponse
// @Failure      429      {object}  OTPErrorResponse
// @Failure      500      {object}  OTPErrorResponse
// @Router       /v1/auth/otp/verify [post]
func (h *AuthOTPHandler) VerifyOTP(c *fiber.Ctx) error {
	var req OTPVerifyPayload
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(OTPErrorResponse{
			ErrorCode: "INVALID_REQUEST",
			Message:   "invalid JSON request body",
		})
	}

	res, err := h.svc.VerifyOTP(c.UserContext(), req.Phone, req.OTP)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidPhoneNumber):
			return c.Status(fiber.StatusBadRequest).JSON(OTPErrorResponse{
				ErrorCode: "INVALID_PHONE_NUMBER",
				Message:   err.Error(),
			})
		case errors.Is(err, domain.ErrOTPMaxAttempts):
			return c.Status(fiber.StatusTooManyRequests).JSON(OTPErrorResponse{
				ErrorCode: "OTP_MAX_ATTEMPTS",
				Message:   err.Error(),
			})
		case errors.Is(err, domain.ErrOTPInvalidOrExpired):
			return c.Status(fiber.StatusUnauthorized).JSON(OTPErrorResponse{
				ErrorCode: "OTP_INVALID_OR_EXPIRED",
				Message:   err.Error(),
			})
		default:
			return c.Status(fiber.StatusInternalServerError).JSON(OTPErrorResponse{
				ErrorCode: "INTERNAL_SERVER_ERROR",
				Message:   "failed to verify OTP",
			})
		}
	}

	c.Cookie(&fiber.Cookie{
		Name:     middleware.CookieTokenName,
		Value:    res.Token,
		Path:     "/",
		MaxAge:   int(service.DefaultAuthTokenTTL.Seconds()),
		HTTPOnly: true,
		Secure:   c.Protocol() == "https",
		SameSite: fiber.CookieSameSiteLaxMode,
	})

	return c.Status(fiber.StatusOK).JSON(res)
}
