# Ticket 01: Backend-Go 4 Thin Endpoints, Cookie/SSE Auth, CORS & Swagger

**Status:** closed
**Depends On:** none
**Outermost Testing Seam:** Go Fiber `app.Test()` HTTP boundary (`go test -v -race ./...`)

## Acceptance Criteria
- [x] `POST /v1/auth/otp/request` normalizes Thai phone numbers, issues OTP with **5-minute TTL**, and enforces **60-second resend cooldown** (`429` with `retry_after_sec`).
- [x] `POST /v1/auth/otp/verify` enforces **max 5 failed verify attempts** per challenge, signs `_bn_token` JWT, sets HTTP-only `SameSite=Lax` `_bn_token` cookie, and returns `{ token, guardian }`.
- [x] `jwtmid` accepts either `Authorization: Bearer <token>` or HTTP-only `_bn_token` cookie (supporting native `EventSource` SSE auth).
- [x] Fiber CORS middleware configured with `AllowCredentials: true` and explicit `FRONTEND_ORIGIN` (never `*`), with `FRONTEND_ORIGIN` and `STRIPE_SECRET_KEY` added to `compose.yaml` and `.env.example` so `TestRuntimeEnvParity` passes.
- [x] `GET /v1/guardian/quota` (JWT-protected) returns `FairUseQuota` metrics (`used_seconds`, `limit_seconds`, `grace_max_seconds`, `used_minutes`, `limit_minutes`, `percent_used`, `in_grace_eligible`, `plan_tier`).
- [x] `POST /v1/billing/checkout` (JWT-protected) calls `CheckoutSessionCreator` with `FRONTEND_ORIGIN` return URLs (`?checkout=success` / `?checkout=cancel`) and returns `{ checkout_url, session_id }`.
- [x] All 4 endpoints have `go-fiber-swagger` annotations, `swag init` regenerates `backend-go/docs/`, and `go test -count=1 -v -race ./...` + `go build ./...` pass.
