# Scam-Shield Co-Pilot

*Scam-Shield Co-Pilot — ผู้ช่วยอัจฉริยะคัดกรองสายมิจฉาชีพแบบเรียลไทม์สำหรับผู้สูงอายุ*

Scam-Shield Co-Pilot is a real-time phone scam screening system for older adults and their families. A ProtectedSenior opts into screening by starting a Trigger-Only SIP 3-Way Call Bridge; the system scores caller utterances and sends live risk events to the Guardian, escalating only when risk warrants an intervention.

- **Live staging demo:** [https://scam-shield-liff.onrender.com](https://scam-shield-liff.onrender.com)
- **Live Swagger API:** [https://scam-shield-api-gvar.onrender.com/swagger/index.html](https://scam-shield-api-gvar.onrender.com/swagger/index.html)

## Product and business highlights

- **Intervene during the call:** Trigger-Only screening starts through the SIP 3-Way Call Bridge. Risk scoring is real time, with Guardian alerts and a consented voice warning for high-risk calls.
- **Unit economics target:** 61.7%–71.8% gross margin and break-even at 328–381 households.
- **FairUseQuota:** 25 screening minutes per household each month, plus a 5-minute Soft-Cap Grace Finish for an active call. The `plus_60` upgrade adds 60 minutes.
- **PDPA Section 26 privacy design:** VoiceProfile creation requires explicit consent. The 30-second source sample is uploaded to S3 only transiently and deleted immediately after synthesis; users can permanently erase the resulting profile and audio (Right to Erasure). Raw call audio is not persisted.

## Architecture

```mermaid
flowchart LR
  Senior[ProtectedSenior starts screened call] --> SIP[Trigger-Only SIP 3-Way Call Bridge]
  SIP --> Go["Botnoi 5-Layer Go Fiber Backend<br/>handler → service → repository → domain → infra"]
  Go --> AI["FastAPI AI scorer<br/>ai-fastapi"]
  Go --> Mongo[(MongoDB)]
  Go --> Redis[(Redis Cache-Aside)]
  Go --> S3[(AWS S3<br/>transient sample and synthesized warning audio)]
  Go --> SQS[(AWS SQS<br/>asynchronous alerts)]
  Go --> Contract["Shared SSE Event Contract<br/>docs/contracts/sse-events.json"]
  Contract --> UI[Guardian LIFF live alerts]
  Go --> Stripe["Stripe webhook and development checkout<br/>idempotent quota credit"]
```

The Go backend separates request handling, application services, repository interfaces/adapters, domain models, and infrastructure concerns. MongoDB provides persistent data stores where configured; Redis provides fast caller and quota-related cache paths. The shared SSE contract keeps backend events and the LIFF alert client aligned. Stripe webhook processing and the local development checkout flow guard quota credits against duplicate processing.

## Engineering quality and CI

GitHub Actions runs the same three CI jobs defined in [`.github/workflows/ci.yml`](.github/workflows/ci.yml):

- **`go-backend`:** `go test -v -race ./...`, `go build ./...`, and a generated Swagger drift check. Coverage includes `TestRuntimeEnvParity`, `TestSSEEventContract`, `TestDevCheckoutFlow`, OTP TTL/cooldown/lockout and concurrent single-use verification, webhook replay/idempotency, and call/quota behavior.
- **`python-ai-and-loadtest`:** `pytest -v` (9 tests), including multi-turn scam escalation and legitimate-corpus false-positive-rate guardrails; also compiles `loadtest/locustfile.py`.
- **`frontend-liff`:** `npm run typecheck` (`tsc --noEmit`), `npm run test` (35 Vitest/React Testing Library tests), and `npm run build` (Vite production build).

To reproduce CI locally, see the commands in [Verification](#verification).

### Staging load benchmark

The Docker Compose benchmark could not run because `docker info` could not connect to the Docker Engine named pipe. I installed Locust into the available Python environment and ran a separate 30-second load test against the Go server in its in-memory fallback configuration; those numbers do not measure the requested Compose stack or MongoDB/Redis/FastAPI integrations.

| Standalone fallback run (20 users, 30 seconds) | Observed |
| --- | --- |
| Requests | 1,695 |
| p95 latency | 2,000 ms |
| Requests per second | 59.07 |
| Error rate | 0% |

The fallback run met the 3,000 ms p95 target. The Docker Compose benchmark gate remains **unverified**.

To reproduce the standalone headless run, start the backend in its default in-memory mode in one terminal, then run this from the repository root in another terminal (with Locust installed):

```powershell
Push-Location backend-go
go run ./cmd/server
```

```powershell
python -m locust -f loadtest/locustfile.py --headless --host http://127.0.0.1:8080 --users 20 --spawn-rate 5 --run-time 30s --only-summary
```

The recorded standalone run used this scenario and observed 1,695 requests, 2,000 ms p95 latency, 59.07 requests/second, and 0% errors. These standalone figures are not evidence for the Compose stack. When Docker Engine is available, run `docker compose up -d --build`, run the same Locust command with `--host http://127.0.0.1:8080`, then run `docker compose down -v`; record the Compose metrics separately.

## Quick-start local demo

Prerequisites: Go, Node.js/npm, Python, and the `ai-fastapi/.venv` with `ai-fastapi/requirements.txt` installed. The demo uses local in-memory stores unless external service configuration is supplied.

1. From the repository root, start all three demo services:

   ```powershell
   .\scripts\dev-demo.ps1
   ```

   It starts FastAPI at `http://127.0.0.1:8000`, the Go backend at `http://localhost:8080`, and the LIFF frontend at `http://localhost:5173`.

2. Open `http://localhost:5173`, sign in as the Guardian, and register the ProtectedSenior phone number in the app. Keep the browser on the Live Alerts view (`http://localhost:5173/?tab=alerts`).

3. In another PowerShell window, send the sample call and escalating utterances:

   ```powershell
   .\scripts\fire-demo-alert.ps1 -CallerId <registered-senior-phone>
   ```

   **For the live SSE alert to appear in the browser, the Guardian signed in at `http://localhost:5173` must own the registered ProtectedSenior phone used as `CallerId`.** Register that phone to the logged-in Guardian first, then pass that exact number as `-CallerId`. If you omit `-CallerId`, the script bootstraps a separate demo Guardian (`0815551111`) and senior phone (`0815552222`); sign into the browser as that demo Guardian to see its event.

The script prints the risk progression and verifies the demo reached HIGH or CRITICAL with masked phone data. Stop the three service windows when finished.

## 90-second demo video

**Demo video:** _Add the 90-second demo video link here._

## Verification

Run these from the repository root (PowerShell on Windows):

```powershell
# Tracked secret and environment file audit
git ls-files ".env*" "*secret*" "*.pem" "*.key"

# Go backend
Push-Location backend-go
go test -count=1 -v -race ./...
go build ./...
go run github.com/swaggo/swag/cmd/swag@latest init -g cmd/server/main.go -o docs
git diff --exit-code docs
Pop-Location

# FastAPI and load-test syntax
Push-Location ai-fastapi
.\.venv\Scripts\pytest.exe -v
Pop-Location
python -m py_compile loadtest/locustfile.py

# LIFF frontend
Push-Location frontend-liff
npm run typecheck
npm run test
npm run build
Pop-Location
```
