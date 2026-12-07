# Session Retrospective — Scam-Shield Co-Pilot MVP

Ordered by severity (highest impact first).

## 1. [Automated Checks] No CI workflow or pre-commit guardrail in repo (High)
- **What happened:** The repo launched without `.github/workflows/` or a pre-commit hook. As a result, `loadtest/__pycache__/locustfile.cpython-312.pyc` was accidentally committed in Wave 4 and only caught during `/code-review`.
- **Recommendation:** Add a minimal GitHub Actions workflow (`.github/workflows/ci.yml`) running:
  - `cd backend-go && go test -race ./... && go build ./...`
  - `cd ai-fastapi && pytest -v`
  - `python -m py_compile loadtest/locustfile.py`
  - Plus a root `.gitignore` check (already added) so `__pycache__/` and `.venv/` are never staged.

## 2. [Coding Standards / Automated Checks] Runtime entrypoint wiring drifted from `compose.yaml` (High)
- **What happened:** Tickets 01–07 passed all `app.Test` integration tests using in-memory repositories and stub AI clients, while `backend-go/cmd/server/main.go` initially ignored `AI_FASTAPI_URL`, `MONGO_URI`, `REDIS_ADDR`, and `STRIPE_WEBHOOK_SECRET` defined in `compose.yaml`. Spec compliance review caught this gap.
- **Recommendation:** Add a deterministic check / smoke test in `cmd/server` (or `compose.yaml` validation test) verifying every environment variable declared in `compose.yaml` is read in `cmd/server/main.go` and wired into `app.Config`.

## 3. [Automated Checks] Swagger route & generated `docs/` check (Medium)
- **What happened:** Handler annotations (`@Summary`, `@Router`, etc.) were written from Ticket 01 onward, but `swag init` and `fiberApp.Get("/swagger/*", swagger.HandlerDefault)` were omitted until code review.
- **Recommendation:** Add `swag init -g cmd/server/main.go -o docs` + `git diff --exit-code backend-go/docs` to the CI script so Swagger annotations and generated `docs/` cannot drift.

## 4. [Navigation / `CLAUDE.md`] Keep `CLAUDE.md` pointers crisp as the repo grows (Low)
- **What happened:** Agents located `backend-go/`, `ai-fastapi/`, and `.scratch/scam-shield-mvp/` quickly because `CLAUDE.md` stayed concise.
- **Recommendation:** Keep `CLAUDE.md` strictly as navigation pointers (per `writing-for-agents`: front-load branch triggers, push reference details into `docs/agents/`). Add pointers to `.env.example` and `scripts/setup-credentials.sh` if onboarding future agents.
