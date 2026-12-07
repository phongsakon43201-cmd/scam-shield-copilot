package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// DevCheckoutSessionCreator is a deterministic default CheckoutSessionCreator
// used in local development and tests when STRIPE_SECRET_KEY is not configured.
type DevCheckoutSessionCreator struct {
	seq atomic.Uint64
}

// NewDevCheckoutSessionCreator constructs a deterministic DevCheckoutSessionCreator.
func NewDevCheckoutSessionCreator() *DevCheckoutSessionCreator {
	return &DevCheckoutSessionCreator{}
}

// CreateCheckoutSession generates a deterministic checkout session ID and URL
// embedding the configured success and cancel return URLs.
func (c *DevCheckoutSessionCreator) CreateCheckoutSession(_ context.Context, input CheckoutSessionInput) (*CheckoutSessionOutput, error) {
	n := c.seq.Add(1)
	sessionID := fmt.Sprintf("cs_dev_%s_%06d", input.Plan, n)
	q := url.Values{}
	q.Set("plan", input.Plan)
	q.Set("success_url", input.SuccessURL)
	q.Set("cancel_url", input.CancelURL)
	checkoutURL := fmt.Sprintf("https://checkout.stripe.com/c/pay/%s?%s", sessionID, q.Encode())
	return &CheckoutSessionOutput{
		SessionID:   sessionID,
		CheckoutURL: checkoutURL,
	}, nil
}

// StripeCheckoutSessionCreator creates real Stripe Checkout sessions via the Stripe REST API.
type StripeCheckoutSessionCreator struct {
	secretKey  string
	apiBaseURL string
	httpClient *http.Client
}

// NewStripeCheckoutSessionCreator constructs a StripeCheckoutSessionCreator backed by STRIPE_SECRET_KEY.
func NewStripeCheckoutSessionCreator(secretKey string, client *http.Client) *StripeCheckoutSessionCreator {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &StripeCheckoutSessionCreator{
		secretKey:  strings.TrimSpace(secretKey),
		apiBaseURL: "https://api.stripe.com",
		httpClient: client,
	}
}

// CreateCheckoutSession calls POST /v1/checkout/sessions on Stripe's API.
func (s *StripeCheckoutSessionCreator) CreateCheckoutSession(ctx context.Context, input CheckoutSessionInput) (*CheckoutSessionOutput, error) {
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", input.SuccessURL)
	form.Set("cancel_url", input.CancelURL)
	form.Set("client_reference_id", input.GuardianID)
	form.Set("metadata[guardian_id]", input.GuardianID)
	form.Set("metadata[plan]", input.Plan)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", "thb")

	switch input.Plan {
	case "topup_30":
		form.Set("line_items[0][price_data][unit_amount]", "4900")
		form.Set("line_items[0][price_data][product_data][name]", "Scam-Shield Top-Up (+30 minutes)")
	default:
		form.Set("line_items[0][price_data][unit_amount]", "9900")
		form.Set("line_items[0][price_data][product_data][name]", "Scam-Shield Plus (+60 minutes)")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.apiBaseURL+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("stripe checkout api returned status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var parsed struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
		return nil, fmt.Errorf("decode stripe checkout response: %w", err)
	}
	if parsed.ID == "" || parsed.URL == "" {
		return nil, fmt.Errorf("stripe checkout response missing id or url")
	}
	return &CheckoutSessionOutput{
		SessionID:   parsed.ID,
		CheckoutURL: parsed.URL,
	}, nil
}
