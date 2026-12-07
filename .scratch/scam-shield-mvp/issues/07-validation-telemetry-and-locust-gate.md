# 07: 14-Day Validation Telemetry Summary & Podman/Locust `<= 3s` Latency Gate

**What to build:** Implement PII-masked 14-day B2C validation telemetry summary (`GET /v1/validation/summary` under `jwtmid` with `go-fiber-swagger` annotations) tracking activation rate, end-to-end intervention latency, false-positive feedback, hang-up outcomes, and real paid WTP conversion, plus Podman Compose (`Containerfile` + `compose.yaml`) and Locust load test (`loadtest/locustfile.py`) verifying `<= 3s` latency.

**Blocked by:** 05: Real-Time `ScreenedCall` Risk State Machine, 30s Cooldown, Go Fiber SSE & SQS LINE Push; 06: Stripe Webhook Idempotency for Plus (60 min) Upgrade & Quota Top-Up

**Status:** closed

## Acceptance Criteria
- [x] `GET /v1/validation/summary` returns aggregated 14-day KPIs (`activationRate`, `p95LatencyMs`, `highRiskHangupRate`, `falsePositiveRate`, `realPaidWtpRate`) with zero raw PII or raw audio.
- [x] Endpoint includes `go-fiber-swagger` annotations.
- [x] `compose.yaml` (Podman-compatible) wires `backend-go`, `ai-fastapi`, MongoDB, and Redis cleanly.
- [x] `loadtest/locustfile.py` exercises concurrent inbound calls + utterances + SSE streams and asserts `<= 3s` intervention latency.
- [x] Full `go test -v -race ./...` and `pytest -v` suites pass cleanly.
