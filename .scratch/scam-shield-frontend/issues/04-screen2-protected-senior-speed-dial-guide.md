# Ticket 04: Screen 2 — ProtectedSenior Setup & Speed-Dial #1 Guide (Layout A)

**Status:** ready-for-agent
**Depends On:** `02-frontend-shell-tokens-nav-and-ci`
**Outermost Testing Seam:** React Testing Library + mocked `fetch` boundary (`GET/POST /v1/guardian/seniors/phones`)

## Acceptance Criteria
- [ ] Implements Layout A (Guided Stack) for Screen 2 matching `prototype/frontend-layouts` (`143c2ad`).
- [ ] Lists and registers up to 2 `ProtectedSenior` numbers per `Guardian` household (`GET/POST /v1/guardian/seniors/phones`), hiding E.164/technical jargon behind friendly Thai phone validation.
- [ ] Displays senior-friendly visual keypad Speed-Dial `#1` guide with `>= 20px` typography, high-contrast card, and 1-tap copy/share instructions for the senior.
- [ ] All interactive controls meet `>= 48px` tap target height and AAA contrast.
- [ ] Passes `npm run typecheck`, `npm run test`, and `npm run build`.
