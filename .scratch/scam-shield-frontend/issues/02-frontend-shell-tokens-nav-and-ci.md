# Ticket 02: Frontend-LIFF Scaffold, AAA Design Tokens, Guided/3-Tab Shell & CI

**Status:** ready-for-agent
**Depends On:** `01-backend-otp-quota-checkout-cors`
**Outermost Testing Seam:** Vitest + React Testing Library (`render(<App />)` + `window.location` / `fetch` boundary)

## Acceptance Criteria
- [ ] Initialize `frontend-liff/` with Vite + React + TypeScript (`package.json`, `tsconfig.json`, `vite.config.ts`, `index.html`).
- [ ] Create `src/styles/tokens.css` with AAA light theme (`>= 7:1` contrast: `#F8FAFC`, `#FFFFFF`, `#0F172A`, `#1E3A8A`, `#0F766E`, `#92400E`, `#991B1B`), `>= 48px` tap targets, and `>= 20px` senior-guide classes using Baseline Widely available CSS.
- [ ] Implement Hybrid Navigation Shell: Guided Setup (`1 -> 2`) for new `Guardian` households, 3-Tab Home Shell (`เฝ้าระวัง`, `ผู้สูงอายุ`, `เสียงและโควตา`), and LINE Critical Alert deep-link routing directly to `เฝ้าระวัง`.
- [ ] Create typed API client (`src/api/client.ts`) aligned with `backend-go/docs/swagger.yaml` (`credentials: "include"` for cookie auth).
- [ ] Wire `frontend-liff` job (`npm ci`, `npm run typecheck`, `npm run test`, `npm run build`) into `.github/workflows/ci.yml`.
- [ ] `npm run typecheck`, `npm run test`, and `npm run build` pass cleanly.
