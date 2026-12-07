# Scam-Shield Co-Pilot — Milestone 2 Specification (Mobile-First LINE LIFF / Web App)

**Branch:** `feat/scam-shield-frontend` (from `main` @ `c53842a`)
**UI Decision Source:** `prototype/frontend-layouts` (`143c2ad` — `.scratch/scam-shield-mvp/prototype-frontend-layouts.html`)
**Backend Contract Source:** `backend-go/docs/swagger.yaml` & `.scratch/scam-shield-mvp/spec.md`
**Domain Language:** `GLOSSARY.md` (`Guardian`, `ProtectedSenior`, `VoiceProfile`, `ScreenedCall`, `FairUseQuota`)

---

## 1. Approved Architecture & Layout Direction (Hybrid)

- **Frontend Stack:** Vite + React + TypeScript SPA under `frontend-liff/`.
- **Hybrid Layout Direction (from `prototype/frontend-layouts`):**
  - **Layout A (Guided Stack):** Screen 1 (Onboarding & PDPA ม.26 `VoiceProfile`), Screen 2 (`ProtectedSenior` Setup & Speed-Dial `#1` Guide), and Screen 4 (`FairUseQuota` & Stripe Billing).
  - **Layout B (Sticky Dock):** Exclusively on Screen 3 (Live Scam-Alert Dashboard) so the `โทรหาท่านทันที` (`tel:`) button stays pinned above the 3-tab Bottom Nav during `HIGH` / `CRITICAL` alerts.
- **Navigation Shell:**
  - First-time `Guardian` households enter **Guided Setup (`1 -> 2`)** before reaching the **3-Tab Home Shell** (`เฝ้าระวัง` / `ผู้สูงอายุ` / `เสียงและโควตา`).
  - Deep links from LINE Critical Alerts bypass setup stepper and open directly on `เฝ้าระวัง` (Live Dashboard).
- **Accessibility & Visual Tokens:**
  - AAA Light Theme (`>= 7:1` contrast): `#F8FAFC` background, `#FFFFFF` surface, `#0F172A` primary ink, `#1E3A8A` primary action, `#0F766E` safe, `#92400E` medium warning, `#991B1B` critical emergency (reserved strictly for `HIGH`/`CRITICAL` active calls).
  - Tap targets: `min-height: 48px` (`52px` primary actions); Senior Speed-Dial Guide typography: `>= 20px`.
  - End-user copy: Calm, plain Thai with **zero** technical jargon (never display `SSE`, `SQS`, `E.164`, `JWT`, `Redis`, `MongoDB`, or `PDPA Section 26` code/acronyms raw to stressed families).

---

## 2. Backend Contract Extensions (Ticket 01 — `backend-go/`)

Add 4 thin endpoints + CORS + cookie/SSE auth support to `backend-go/` and regenerate `backend-go/docs/`:

1. **`POST /v1/auth/otp/request`**
   - Request: `{ "phone": "0812345678" }` (normalized to E.164).
   - Guardrails: **5-minute OTP TTL**, **60-second resend cooldown** per phone (`429 Too Many Requests` with `retry_after_sec`).
2. **`POST /v1/auth/otp/verify`**
   - Request: `{ "phone": "0812345678", "otp": "123456" }`.
   - Guardrails: **max 5 failed verify attempts** per challenge before invalidation/lock (`429`/`401`), constant-time/safe comparison.
   - Success: creates/loads `Guardian`, signs `_bn_token` JWT, sets HTTP-only `SameSite=Lax` cookie `_bn_token` (for native `EventSource` SSE auth) AND returns `{ "token", "guardian" }`.
3. **`GET /v1/guardian/quota`** (JWT-protected via `_bn_token` cookie or `Authorization: Bearer`)
   - Returns `FairUseQuota` summary: `{ "guardian_id", "month_key", "used_seconds", "limit_seconds", "grace_max_seconds", "used_minutes", "limit_minutes", "percent_used", "in_grace_eligible", "plan_tier" }`.
4. **`POST /v1/billing/checkout`** (JWT-protected)
   - Request: `{ "plan": "plus_60" }` (or top-up).
   - Calls `CheckoutSessionCreator` interface with `FRONTEND_ORIGIN` success/cancel return URLs (`?checkout=success` / `?checkout=cancel`) and returns `{ "checkout_url", "session_id" }`.
5. **SSE Auth & CORS (`jwtmid` + Fiber CORS):**
   - `jwtmid` accepts either `Authorization: Bearer <token>` or HTTP-only `_bn_token` cookie.
   - Fiber CORS configured with `AllowCredentials: true` and explicit `FRONTEND_ORIGIN` (never `*`), plus `FRONTEND_ORIGIN` & `STRIPE_SECRET_KEY` parity in `compose.yaml` and `.env.example`.

---

## 3. Frontend Vertical Slices (Tickets 02–06 — `frontend-liff/`)

- **Ticket 02 (Shell, Tokens, Nav & CI):** Vite + React + TS scaffold, `tokens.css` (AAA contrast + `>=48px` targets + `>=20px` senior typography), Guided Setup (`1 -> 2`) vs 3-Tab Home Shell + LINE deep-link route, typed API client, and `.github/workflows/ci.yml` `frontend-liff` job (`npm ci`, `npm run typecheck`, `npm run test`, `npm run build`).
- **Ticket 03 (Screen 1 — Onboarding & PDPA ม.26 `VoiceProfile`):** OTP request/verify (showing 60s resend countdown & remaining attempts/errors in plain Thai), explicit PDPA ม.26 consent checkbox, 30-second voice sample capture/upload with immediate raw-sample deletion assurance, and permanent `ลบโปรไฟล์เสียงถาวร` (`DELETE /v1/guardian/voice-profile`) confirmation dialog.
- **Ticket 04 (Screen 2 — `ProtectedSenior` Setup & Speed-Dial `#1` Guide):** Register up to 2 phone numbers (`POST/GET /v1/guardian/seniors/phones`) with friendly Thai validation, plus `>=20px` high-contrast visual keypad guide for setting Speed-Dial `#1` and 1-tap Share/Copy instructions.
- **Ticket 05 (Screen 3 — Live Scam-Alert Dashboard, Layout B Sticky Dock):** Connects `new EventSource(..., { withCredentials: true })` to `GET /v1/guardian/alerts/stream`, renders `LOW`/`MEDIUM` calm status vs `HIGH`/`CRITICAL` crimson urgent banner, masked transcript timeline, 30-second voice-injection cooldown countdown, sticky `โทรหาท่านทันที` (`tel:`) dock above Bottom Nav, and post-call feedback (`POST /v1/guardian/calls/{call_id}/feedback`).
- **Ticket 06 (Screen 4 — `FairUseQuota` & Stripe Plus Checkout):** Renders `GET /v1/guardian/quota` 25-minute bar with `>=80%` (20m) and `>=100%` (25m) warning states, `+5 นาทีคุ้มครองต่อเนื่องจนจบสาย` Grace Protection explainer, 1-tap `POST /v1/billing/checkout` redirect, and `?checkout=success` / `?checkout=cancel` return handling that refetches `GET /v1/guardian/quota` and shows a calm Thai confirmation or retry banner.

---

## 4. Dependency Graph & Parallel Execution

```mermaid
flowchart LR
    T01["01: backend-go 4 Thin Endpoints + Cookie/CORS + Swagger"] --> T02["02: frontend-liff Shell, AAA Tokens, Nav & CI"]
    T02 --> T03["03: Screen 1 — OTP & PDPA ม.26 VoiceProfile"]
    T02 --> T04["04: Screen 2 — ProtectedSenior & Speed-Dial #1 Guide"]
    T02 --> T05["05: Screen 3 — Live SSE Dashboard (Sticky Dock)"]
    T02 --> T06["06: Screen 4 — FairUseQuota & Stripe Return Flow"]
```

Tickets `03`, `04`, `05`, and `06` depend **only** on `02` and can run in parallel.
