package handler

import (
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/service"
)

// CreateVoiceProfileRequest is the JSON payload for POST /v1/guardian/voice-profile.
type CreateVoiceProfileRequest struct {
	GuardianID        string `json:"guardian_id,omitempty" example:"guardian-123"`
	ConsentGranted    bool   `json:"consent_granted" example:"true"`
	SampleAudioBase64 string `json:"sample_audio_base64" example:"UklGRg=="`
	WarningText       string `json:"warning_text,omitempty" example:"แม่ครับ วางสายก่อนนะครับ"`
}

// VoiceProfileResponse represents a synthesized VoiceProfile for a Guardian.
type VoiceProfileResponse struct {
	ID                string     `json:"id" example:"vp-123"`
	GuardianID        string     `json:"guardian_id" example:"guardian-123"`
	ConsentPDPA26     bool       `json:"consent_pdpa_26" example:"true"`
	ConsentRecordedAt *time.Time `json:"consent_recorded_at,omitempty"`
	WarningMP3Key     string     `json:"warning_mp3_key" example:"voice-profiles/guardian-123/warning.mp3"`
	Status            string     `json:"status" example:"READY"`
	CreatedAt         time.Time  `json:"created_at"`
}

// EraseVoiceProfileResponse confirms PDPA Right to Erasure completion.
type EraseVoiceProfileResponse struct {
	Status     string `json:"status" example:"erased"`
	GuardianID string `json:"guardian_id" example:"guardian-123"`
}

// VoiceProfileHandler exposes PDPA Section 26 VoiceProfile creation and Right to Erasure endpoints.
type VoiceProfileHandler struct {
	svc *service.VoiceProfileService
}

// NewVoiceProfileHandler constructs a VoiceProfileHandler.
func NewVoiceProfileHandler(svc *service.VoiceProfileService) *VoiceProfileHandler {
	return &VoiceProfileHandler{svc: svc}
}

// CreateVoiceProfile handles POST /v1/guardian/voice-profile.
//
// @Summary      Create Guardian VoiceProfile with PDPA Section 26 consent
// @Description  Requires explicit PDPA Section 26 consent, uploads the 30s voice sample transiently to S3, synthesizes a warning .mp3 via FastAPI, and immediately deletes the raw 30s sample from S3 on both success and failure.
// @Tags         VoiceProfile
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string                     false  "Bearer JWT token (or _bn_token cookie)"
// @Param        request        body      CreateVoiceProfileRequest  true   "PDPA consent and 30s voice sample payload"
// @Success      201            {object}  VoiceProfileResponse
// @Failure      400            {object}  ErrorResponse
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      422            {object}  ErrorResponse
// @Failure      502            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/guardian/voice-profile [post]
func (h *VoiceProfileHandler) CreateVoiceProfile(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	var req CreateVoiceProfileRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid JSON request body",
			Code:  "INVALID_REQUEST",
		})
	}

	if bodyGuardian := strings.TrimSpace(req.GuardianID); bodyGuardian != "" && bodyGuardian != guardianID {
		return c.Status(fiber.StatusForbidden).JSON(ErrorResponse{
			Error: domain.ErrForbiddenHousehold.Error(),
			Code:  "FORBIDDEN_HOUSEHOLD",
		})
	}

	if !req.ConsentGranted {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(ErrorResponse{
			Error: domain.ErrPDPA26ConsentRequired.Error(),
			Code:  "PDPA_26_CONSENT_REQUIRED",
		})
	}

	sampleBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.SampleAudioBase64))
	if err != nil || len(sampleBytes) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid or empty base64 voice sample",
			Code:  "INVALID_VOICE_SAMPLE",
		})
	}

	profile, err := h.svc.CreateVoiceProfile(c.UserContext(), service.CreateVoiceProfileInput{
		GuardianID:    guardianID,
		ConsentPDPA26: req.ConsentGranted,
		SampleAudio:   sampleBytes,
		WarningText:   req.WarningText,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrPDPA26ConsentRequired):
			return c.Status(fiber.StatusUnprocessableEntity).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "PDPA_26_CONSENT_REQUIRED",
			})
		case errors.Is(err, domain.ErrVoiceSampleRequired):
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "INVALID_VOICE_SAMPLE",
			})
		case errors.Is(err, domain.ErrVoiceSynthesisFailed):
			return c.Status(fiber.StatusBadGateway).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "VOICE_SYNTHESIS_FAILED",
			})
		default:
			return mapDomainError(c, err)
		}
	}

	return c.Status(fiber.StatusCreated).JSON(VoiceProfileResponse{
		ID:                profile.ID,
		GuardianID:        profile.GuardianID,
		ConsentPDPA26:     profile.ConsentPDPA26,
		ConsentRecordedAt: profile.ConsentRecordedAt,
		WarningMP3Key:     profile.WarningMP3Key,
		Status:            profile.Status,
		CreatedAt:         profile.CreatedAt,
	})
}

// DeleteVoiceProfile handles DELETE /v1/guardian/voice-profile.
//
// @Summary      Permanently erase Guardian VoiceProfile (PDPA Right to Erasure)
// @Description  Permanently deletes the authenticated Guardian's VoiceProfile metadata, Redis cache entry, and synthesized warning .mp3 from S3.
// @Tags         VoiceProfile
// @Accept       json
// @Produce      json
// @Param        Authorization  header    string  false  "Bearer JWT token (or _bn_token cookie)"
// @Success      200            {object}  EraseVoiceProfileResponse
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Failure      404            {object}  ErrorResponse
// @Failure      500            {object}  ErrorResponse
// @Router       /v1/guardian/voice-profile [delete]
func (h *VoiceProfileHandler) DeleteVoiceProfile(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	if err := h.svc.EraseVoiceProfile(c.UserContext(), guardianID); err != nil {
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(EraseVoiceProfileResponse{
		Status:     "erased",
		GuardianID: guardianID,
	})
}
