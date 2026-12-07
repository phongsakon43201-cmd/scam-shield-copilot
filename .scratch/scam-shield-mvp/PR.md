## Summary

Implements the **Scam-Shield Co-Pilot** B2C MVP (`feat/scam-shield-mvp` -> `main`) across Go Fiber 5-layer backend (`backend-go/`) and FastAPI AI scoring/synthesis (`ai-fastapi/`), plus Podman-compatible `compose.yaml` and Locust load-test gate (`loadtest/locustfile.py`).

```text
scam-shield-copilot/
├── backend-go/
│   ├── cmd/server/main.go          # Env wiring (JWT, Stripe, Mongo, Redis, FastAPI)
│   ├── docs/                       # Generated go-fiber-swagger OpenAPI specs
│   └── internal/
│       ├── domain/                 # Guardian, ProtectedSenior, VoiceProfile, ScreenedCall, FairUseQuota
│       ├── repository/             # Memory stores, MongoDriverPhoneStore, GoRedisStringClient, HTTP FastAPI clients
│       ├── service/                # Auth/phone limits, SIP quota & grace, PDPA ม.26 S3 erasure, Risk State Machine, Stripe idempotency, KPIs
│       ├── handler/                # Go Fiber HTTP + SSE handlers with swaggo annotations
│       └── infra/{middleware,sse}/ # _bn_token JWT + anti-IDOR, per-Guardian SSE broker
├── ai-fastapi/app/                 # /ai/score-utterance & zero-disk /ai/voice-profile/synthesize
├── loadtest/locustfile.py          # Concurrent calls + SSE <= 3s intervention gate
├── scripts/setup-credentials.sh    # Interactive credential wizard (/wizard)
├── compose.yaml                    # backend-go + ai-fastapi + mongo:7 + redis:7-alpine
├── Containerfile.go / Containerfile.ai
└── .env.example
```

```mermaid
sequenceDiagram
    participant SIP as SIP 3-Way Bridge
    participant Go as Go Fiber (5-Layer)
    participant AI as FastAPI AI
    participant SSE as Guardian SSE / SQS LINE

    SIP->>Go: POST /v1/sip/inbound (E.164 Caller ID)
    Go-->>SIP: ALLOW / GRACE (+5m) / REJECTED
    SIP->>Go: POST /v1/sip/utterance
    Go->>AI: POST /ai/score-utterance
    AI-->>Go: riskScore + riskTier
    alt MEDIUM (25-49)
        Go->>SSE: SSE alert (no audio injection)
    else HIGH/CRITICAL (>=50) & Cooldown inactive
        Go->>SSE: SSE Critical + SQS LINE Push + arm 30s cooldown
        Go-->>SIP: play_voice_profile (.mp3)
    end
```

## Evidence

- **Before:** Initial `main` contained only Phase 0–3 planning docs (`spec.md`, `issues/01..07`) with no Go or Python runtime code (`go test` / `pytest` N/A). Two-axis `/code-review` flagged committed `loadtest/__pycache__/`, missing `/swagger/*` route, missing `cmd/server/main.go` env wiring (`AI_FASTAPI_URL`, `MONGO_URI`, `REDIS_ADDR`, `STRIPE_WEBHOOK_SECRET`), Stripe repo error returning 400 instead of 500, and shallow-copied `MaskedTranscripts` in `GetByID`.
- **After (verified after final edit):**
  - `go test -v -race ./...` (in `backend-go/`): **PASS** (`ok scam-shield-copilot/backend-go/internal/app 1.633s`, all 19 top-level tests + subtests passed under `-race`, including `TestHTTPFastAPIClients_ScorerAndSynthesizer`, `TestStripeWebhook_ErrorStatusMapping`, `TestMemoryScreenedCallRepository_GetByIDDeepCopiesTranscripts`).
  - `go build ./...` (in `backend-go/`): **PASS** (exit code 0).
  - `swag init -g cmd/server/main.go -o docs`: **PASS** (generated `docs.go`, `swagger.json`, `swagger.yaml`).
  - `.\.venv\Scripts\pytest.exe -v` (in `ai-fastapi/`): **9 passed** in `3.84s` (zero false `HIGH`/`CRITICAL` escalations on legitimate corpus; zero disk writes on voice synthesis).
  - `python -m py_compile loadtest/locustfile.py`: **PASS** (exit code 0).

## Merge Danger

**Door:** Two-way

All implementation lives on `feat/scam-shield-mvp` in a standalone repo (`scam-shield-copilot/`) separate from `code วิจัย`.

**Blast Radius:** Low

In-memory repositories remain the default when `MONGO_URI`, `REDIS_ADDR`, or `AI_FASTAPI_URL` are unset; production container runtime (`compose.yaml`) requires real credentials via `.env` (`scripts/setup-credentials.sh`) and an external SIP/LINE/AWS/Stripe integration smoke test before live 14-day family validation.
