# 06: Stripe Webhook Idempotency for Plus (60 min) Upgrade & Quota Top-Up

**What to build:** Implement `POST /v1/webhooks/stripe` in `backend-go/` verifying Stripe webhook signatures and recording processed `event.id` with a unique idempotency constraint before crediting `FairUseQuota` (Plus 60-minute plan or minute top-up), ensuring webhook retries never double-credit quota. Include `go-fiber-swagger` annotations.

**Blocked by:** 03: SIP Inbound Edge Guard & `FairUseQuota` (25 min + Soft-Cap Grace +5 min)

**Status:** ready-for-agent

## Acceptance Criteria
- [ ] Rejects invalid or missing Stripe webhook signatures (`400`/`401`).
- [ ] Credits `FairUseQuota` for valid `checkout.session.completed` / `invoice.paid` events (Plus 60 min or top-up) and marks `Guardian` as real-paid WTP converted.
- [ ] Replaying the exact same `event.id` returns `200 OK` idempotently without adding duplicate minutes.
- [ ] Endpoint includes `go-fiber-swagger` annotations.
- [ ] Tested via Go Fiber `app.Test` boundary and passes `go test -v -race ./...`.
