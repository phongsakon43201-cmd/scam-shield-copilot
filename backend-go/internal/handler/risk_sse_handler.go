package handler

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/infra/middleware"
	"scam-shield-copilot/backend-go/internal/infra/sse"
	"scam-shield-copilot/backend-go/internal/service"
)

// SIPUtteranceRequest is the payload sent for each real-time transcribed utterance.
type SIPUtteranceRequest struct {
	CallID      string `json:"call_id" example:"c8f1a2b3-..."`
	Utterance   string `json:"utterance" example:"ต้องโอนเงินไปตรวจสอบบัญชีปลอดภัยทันที"`
	DurationSec int    `json:"duration_sec,omitempty" example:"10"`
}

// RiskSSEHandler exposes real-time utterance scoring and Guardian SSE alert streaming.
type RiskSSEHandler struct {
	riskSvc   *service.RiskScreeningService
	sseBroker *sse.Broker
}

// NewRiskSSEHandler constructs a RiskSSEHandler.
func NewRiskSSEHandler(riskSvc *service.RiskScreeningService, sseBroker *sse.Broker) *RiskSSEHandler {
	return &RiskSSEHandler{
		riskSvc:   riskSvc,
		sseBroker: sseBroker,
	}
}

// IngestUtterance handles POST /v1/sip/utterance.
//
// @Summary      Evaluate real-time ScreenedCall utterance risk
// @Description  Scores a transcribed Thai utterance via FastAPI, updates the Risk State Machine (LOW/MEDIUM/HIGH/CRITICAL), enforces 30s audio cooldown, broadcasts SSE alerts to the owning Guardian, enqueues SQS LINE Push for HIGH/CRITICAL, and bills call seconds without ever storing raw call audio in S3.
// @Tags         SIP
// @Accept       json
// @Produce      json
// @Param        request  body      SIPUtteranceRequest       true  "Real-time utterance payload"
// @Success      200      {object}  service.UtteranceOutcome
// @Failure      400      {object}  ErrorResponse
// @Failure      404      {object}  ErrorResponse
// @Failure      409      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /v1/sip/utterance [post]
func (h *RiskSSEHandler) IngestUtterance(c *fiber.Ctx) error {
	var req SIPUtteranceRequest
	if err := c.BodyParser(&req); err != nil || req.CallID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{
			Error: "invalid utterance request",
			Code:  "INVALID_REQUEST",
		})
	}

	outcome, err := h.riskSvc.ProcessUtterance(c.UserContext(), service.UtteranceInput{
		CallID:      req.CallID,
		Utterance:   req.Utterance,
		DurationSec: req.DurationSec,
	})
	if err != nil {
		if errors.Is(err, domain.ErrCallAlreadyEnded) {
			return c.Status(fiber.StatusConflict).JSON(ErrorResponse{
				Error: err.Error(),
				Code:  "CALL_ALREADY_ENDED",
			})
		}
		return mapDomainError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(outcome)
}

// StreamAlerts handles GET /v1/guardian/alerts/stream (Go Fiber SSE under jwtmid).
//
// @Summary      Subscribe to real-time Guardian SSE scam alerts
// @Description  Opens a Server-Sent Events (text/event-stream) connection scoped strictly to the authenticated Guardian household (anti-IDOR).
// @Tags         Guardian
// @Accept       json
// @Produce      text/event-stream
// @Param        Authorization  header    string  false  "Bearer JWT token (or _bn_token cookie)"
// @Param        max_events     query     int     false  "Optional cap on streamed events before closing (useful for bounded clients/tests)"
// @Success      200            {string}  string  "Server-Sent Events stream"
// @Failure      401            {object}  ErrorResponse
// @Failure      403            {object}  ErrorResponse
// @Router       /v1/guardian/alerts/stream [get]
func (h *RiskSSEHandler) StreamAlerts(c *fiber.Ctx) error {
	guardianID, ok := middleware.GuardianIDFromLocals(c)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(ErrorResponse{
			Error: domain.ErrUnauthorized.Error(),
			Code:  "UNAUTHORIZED",
		})
	}

	maxEvents := 0
	if rawMax := c.Query("max_events"); rawMax != "" {
		if n, err := strconv.Atoi(rawMax); err == nil && n > 0 {
			maxEvents = n
		}
	}

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	ch, unsubscribe := h.sseBroker.Subscribe(guardianID)
	doneCh := c.Context().Done()

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer unsubscribe()

		_, _ = fmt.Fprintf(w, ": connected guardian=%s\n\n", guardianID)
		_ = w.Flush()

		sent := 0
		for {
			select {
			case <-doneCh:
				return
			case evt, open := <-ch:
				if !open {
					return
				}
				payload, err := json.Marshal(evt)
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt.EventType, payload); err != nil {
					return
				}
				if err := w.Flush(); err != nil {
					return
				}
				sent++
				if maxEvents > 0 && sent >= maxEvents {
					return
				}
			}
		}
	})

	return nil
}
