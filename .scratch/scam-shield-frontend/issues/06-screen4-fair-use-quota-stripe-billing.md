# Ticket 06: Screen 4 — FairUseQuota & 1-Tap Stripe Plus Upgrade (Layout A)

**Status:** ready-for-agent
**Depends On:** `02-frontend-shell-tokens-nav-and-ci`
**Outermost Testing Seam:** React Testing Library + mocked `fetch` boundary (`GET /v1/guardian/quota`, `POST /v1/billing/checkout`)

## Acceptance Criteria
- [ ] Implements Layout A (Guided Stack) for Screen 4 matching `prototype/frontend-layouts` (`143c2ad`).
- [ ] Fetches `GET /v1/guardian/quota` and renders the 25-minute monthly bar with `>= 80%` (amber warning) and `>= 100%` (red warning) states.
- [ ] Displays plain-Thai `+5 นาทีคุ้มครองต่อเนื่องจนจบสาย` (Grace Protection) explainer when near/at 100%.
- [ ] 1-tap `อัปเกรดเป็น Plus 60 นาที` triggers `POST /v1/billing/checkout` and redirects to `checkout_url`.
- [ ] Handles Stripe return query states (`?checkout=success` and `?checkout=cancel`) by refetching `GET /v1/guardian/quota` and showing a calm Thai confirmation or retry banner.
- [ ] Passes `npm run typecheck`, `npm run test`, and `npm run build`.
