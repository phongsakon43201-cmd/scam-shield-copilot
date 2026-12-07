# Ticket 05: Screen 3 — Guardian Live Scam-Alert SSE Dashboard (Layout B Sticky Dock)

**Status:** ready-for-agent
**Depends On:** `02-frontend-shell-tokens-nav-and-ci`
**Outermost Testing Seam:** React Testing Library + mocked `EventSource` (`withCredentials: true`) & `fetch` boundary

## Acceptance Criteria
- [ ] Implements Layout B (Sticky Dock) exclusively for Screen 3 matching `prototype/frontend-layouts` (`143c2ad`), keeping `โทรหาท่านทันที` (`tel:`) pinned above the 3-tab Bottom Nav.
- [ ] Connects via `new EventSource(url, { withCredentials: true })` to `GET /v1/guardian/alerts/stream` (with calm reconnect indicator in plain Thai, never exposing "SSE").
- [ ] Distinguishes `LOW` (calm teal), `MEDIUM` (amber watch banner, no audio injection), and `HIGH`/`CRITICAL` (crimson `#991B1B` urgent banner + 30-second voice-injection cooldown countdown).
- [ ] Renders PII-masked transcript timeline and post-call feedback control (`POST /v1/guardian/calls/{call_id}/feedback`).
- [ ] Passes `npm run typecheck`, `npm run test`, and `npm run build`.
