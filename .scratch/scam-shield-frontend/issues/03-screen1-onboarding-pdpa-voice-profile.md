# Ticket 03: Screen 1 — Guardian Onboarding & PDPA ม.26 VoiceProfile (Layout A)

**Status:** closed
**Depends On:** `02-frontend-shell-tokens-nav-and-ci`
**Outermost Testing Seam:** React Testing Library + mocked `fetch` & `MediaRecorder` boundary

## Acceptance Criteria
- [x] Implements Layout A (Guided Stack) for Screen 1 matching `prototype/frontend-layouts` (`143c2ad`).
- [x] OTP request & verify flow (`POST /v1/auth/otp/request`, `POST /v1/auth/otp/verify`) with 60-second resend countdown and plain Thai error messages for expired/locked OTP (zero technical jargon).
- [x] Explicit PDPA ม.26 consent checkbox required before enabling 30-second voice sample recording/upload (`POST /v1/guardian/voice-profile`).
- [x] Displays clear immediate raw-sample deletion assurance ("ระบบลบไฟล์เสียงต้นฉบับทันทีหลังสร้างเสร็จ ไม่เก็บไฟล์เสียงดิบไว้").
- [x] Includes permanent `ลบโปรไฟล์เสียงถาวร` action (`DELETE /v1/guardian/voice-profile`) with explicit confirmation dialog.
- [x] Passes `npm run typecheck`, `npm run test`, and `npm run build`.
