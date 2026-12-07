# Milestone 2 Retrospective — Scam-Shield Co-Pilot Frontend / LINE LIFF

Ordered by severity (highest impact first).

## 1. [Automated Checks / Contract Testing] Named SSE event names drifted between Go handler and React EventSource (High)
- **What happened:** `backend-go/internal/handler/risk_sse_handler.go` emitted named SSE events (`MEDIUM_RISK_WARNING`, `HIGH_RISK_CRITICAL`, `CRITICAL_RISK_ALERT`), while `LiveAlertsScreen.tsx` initially only listened on `onmessage`, `"alert"`, and `"risk_alert"`. Unit tests in Ticket 05 mocked `onmessage` so they passed despite the real-browser mismatch; the two-axis Spec Compliance Review caught it.
- **Recommendation:** Export a shared SSE event-name contract (e.g., documented in `backend-go/docs/swagger.yaml` or a shared JSON fixture under `docs/contracts/sse-events.json`) consumed by both Go tests and `frontend-liff/src/test/screen3-alerts.test.tsx` so event-name drift fails CI deterministically.

## 2. [Coding Standards / Automated Checks] Secondary color tokens passed AA but fell slightly under AAA 7:1 for small text (Medium)
- **What happened:** `--safe: #0F766E` (`5.25:1`) and `--warn: #92400E` (`6.84:1`) matched the initial prototype hex values, which passed WCAG AA (`>=4.5:1`) for large text but missed strict AAA (`>=7:1`) on 13px status chips. Standards Review caught this and darkened them to `#115E59` and `#78350F`.
- **Recommendation:** Add a tiny deterministic contrast test in `frontend-liff/src/test/` that parses `tokens.css` hex pairs and asserts WCAG 2.1 contrast ratio `>= 7.0` for all foreground/background token pairs.

## 3. [Automated Checks] Concurrency race on multi-step service state transitions (Medium)
- **What happened:** `MemoryOTPRepository` was mutex-protected per method, but `AuthOTPService.VerifyOTP` originally executed `Get` -> check -> `Save`/`Delete` without an atomic lock, leaving a TOCTOU window under concurrent retries. Standards Review caught it and added `sync.Mutex` + a concurrent `-race` test.
- **Recommendation:** Keep a standing review rule (or `CODING_STANDARDS.md` entry) requiring a `-race` concurrency test whenever a service performs read-modify-write across repository methods (single-use tokens, quotas, idempotency keys).

## 4. [Tool Economy / Orchestration] Parallel isolated worktrees with shared `node_modules` junction worked cleanly (Low — Keep Doing)
- **What happened:** Giving Tickets 03, 04, 05, and 06 strictly disjoint feature directories (`src/features/{onboarding,seniors,alerts,quota}/`) and junctioning `node_modules` from Ticket 02 allowed all 4 parallel subagents to finish and merge with zero conflicts and zero repeated `npm install` latency.
- **Recommendation:** Keep this exact vertical-slice seam pattern (Shell + shared types in Wave 2, strictly disjoint feature folders in Wave 3) for future milestones.
