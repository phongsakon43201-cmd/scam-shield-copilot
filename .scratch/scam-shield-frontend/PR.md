## Summary

Implements **Milestone 2 (Scam-Shield Co-Pilot Mobile-First Frontend / LINE LIFF)** on `feat/scam-shield-frontend` (branched from `main` @ `c53842a`), adding 4 thin `backend-go/` endpoints + cookie/CORS support and the `frontend-liff/` Vite + React + TypeScript SPA across 4 core screens grounded in `prototype/frontend-layouts` (`143c2ad`).

```text
scam-shield-copilot/
├── backend-go/
│   ├── cmd/server/main.go                    # FRONTEND_ORIGIN + STRIPE_SECRET_KEY wiring
│   ├── docs/                                 # Regenerated Swagger (17 routes total)
│   └── internal/
│       ├── handler/{auth_otp,quota_billing}_handler.go
│       ├── service/{auth_otp,quota_billing}_service.go
│       └── repository/{memory_otp_repo,checkout_session_creator}.go
├── frontend-liff/
│   ├── src/styles/{tokens,global}.css        # AAA light theme (>=7:1), >=48px targets, >=20px senior guide
│   ├── src/api/client.ts                     # Typed API client (credentials: "include")
│   ├── src/App.tsx                           # Guided Setup (1->2) -> 3-Tab Home + LINE deep-link + Stripe return
│   ├── src/features/onboarding/              # Screen 1 (Layout A): OTP, PDPA ม.26, 30s VoiceProfile, Erase dialog
│   ├── src/features/seniors/                 # Screen 2 (Layout A): up to 2 ProtectedSenior + Speed-Dial #1 guide
│   ├── src/features/alerts/                  # Screen 3 (Layout B Sticky Dock): Live EventSource + 30s cooldown + tel:
│   ├── src/features/quota/                   # Screen 4 (Layout A): 25m FairUseQuota + Grace + Stripe checkout
│   └── src/test/                             # 5 Vitest + RTL integration suites (34 tests)
└── .github/workflows/ci.yml                  # Added frontend-liff job (npm ci, typecheck, test, build)
```

```mermaid
sequenceDiagram
    participant LIFF as frontend-liff (LINE LIFF SPA)
    participant Go as backend-go (Go Fiber + CORS)
    LIFF->>Go: POST /v1/auth/otp/request & /verify
    Go-->>LIFF: Set-Cookie _bn_token (HttpOnly, SameSite=Lax)
    LIFF->>Go: GET /v1/guardian/alerts/stream (EventSource withCredentials)
    Go-->>LIFF: MEDIUM_RISK_WARNING / HIGH_RISK_CRITICAL / CRITICAL_RISK_ALERT
    LIFF->>Go: GET /v1/guardian/quota & POST /v1/billing/checkout
    Go-->>LIFF: checkout_url -> ?checkout=success|cancel -> refetch quota
```

## Evidence

- **Before:** `main` (`c53842a`) had Milestone 1 backend + AI services only, with no OTP auth, `GET /v1/guardian/quota`, `POST /v1/billing/checkout`, CORS credentials config, or `frontend-liff/` web app. Two-axis `/code-review` on Milestone 2 caught 4 blocking Spec/Contract bugs (named SSE events dropped, initial 30s cooldown stuck at 0s, Grace box shown at 0% usage, empty `tel:` dock) and 5 Standards Should-Fix items (OTP verify concurrency lock, HTTPS `Secure` cookie flag, comma-separated wildcard CORS, `OnboardingScreen` interval/unmount cleanup, strict AAA contrast on secondary chips).
- **After (verified after final review-fix edit):**
  - `go test -count=1 -v -race ./...` (in `backend-go/`): **PASS** (`cmd/server` `1.853s` including `TestRuntimeEnvParity`; `internal/app` `1.912s` including concurrent OTP single-use & CORS/Secure cookie tests).
  - `go build ./...`: **PASS** (exit code `0`).
  - `swag init -g cmd/server/main.go -o docs && git diff --exit-code docs`: **PASS** (exit code `0`).
  - `npm run typecheck` (in `frontend-liff/`): **PASS** (`tsc --noEmit`, exit code `0`).
  - `npm run test` (in `frontend-liff/`): **PASS** (`Test Files 5 passed (5)`, `Tests 34 passed (34)`).
  - `npm run build` (in `frontend-liff/`): **PASS** (`dist/index.html 0.51 kB`, `index-nvFVRqGx.css 8.37 kB`, `index-BI4Ujmw5.js 268.46 kB`).

## Merge Danger

**Door:** Two-way

All changes live on `feat/scam-shield-frontend` in `scam-shield-copilot/` with zero impact on `code วิจัย`.

**Blast Radius:** Low

In-memory OTP and dev Checkout creators remain the default when `STRIPE_SECRET_KEY` is unset; `FRONTEND_ORIGIN` defaults to `http://localhost:5173` and rejects any `*` wildcard. Production LINE LIFF deployment requires configuring real `FRONTEND_ORIGIN`, `STRIPE_SECRET_KEY`, and SMS OTP sender credentials before live 14-day family validation.
