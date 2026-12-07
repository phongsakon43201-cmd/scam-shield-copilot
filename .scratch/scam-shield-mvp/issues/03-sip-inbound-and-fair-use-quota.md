# 03: SIP Inbound Edge Guard & `FairUseQuota` (25 min + Soft-Cap Grace +5 min)

**What to build:** Implement `POST /v1/sip/inbound` and `POST /v1/sip/hangup` in `backend-go/` with Redis E.164 Caller ID lookup (rejecting unregistered numbers or exhausted households before GenSub), real-second `FairUseQuota` tracking (25 min = 1,500s per `Guardian` household), Soft-Cap Grace Finish (max +5 min = 300s mid-call), and SQS LINE Push alerts at 80% (20 min) and 100% (25 min, with Plus 60-min / top-up CTA). Include `go-fiber-swagger` annotations on every endpoint.

**Blocked by:** 01: Go Fiber 5-Layer Skeleton, `_bn_token`/JWT Auth & `ProtectedSenior` E.164 Registration

**Status:** ready-for-agent

## Acceptance Criteria
- [ ] `POST /v1/sip/inbound` rejects unregistered E.164 Caller IDs and households with `quotaUsedSec >= 1500` immediately (`REJECTED`, 0s billed).
- [ ] Active `ScreenedCall` tracks duration in seconds per `Guardian` household; hitting 1,500s mid-call transitions to `GRACE` (up to +300s) instead of hard-cutting protection.
- [ ] Emits SQS LINE alert once at `>= 80%` (1,200s) and once at `>= 100%` (1,500s with Plus 60-min / top-up CTA).
- [ ] Every endpoint includes `go-fiber-swagger` annotations.
- [ ] Tested via Go Fiber `app.Test` boundary and passes `go test -v -race ./...`.
