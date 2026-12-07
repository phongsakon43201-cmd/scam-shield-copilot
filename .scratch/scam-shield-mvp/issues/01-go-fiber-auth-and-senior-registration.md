# 01: Go Fiber 5-Layer Skeleton, `_bn_token`/JWT Auth & `ProtectedSenior` E.164 Registration

**What to build:** Establish the Go Fiber 5-layer backend (`backend-go/`) with `_bn_token` / JWT auth middleware (`jwtmid`) enforcing `Guardian` household ownership (anti-IDOR), and implement `ProtectedSenior` E.164 phone registration (up to 2 unique numbers per `Guardian` household) backed by repository + Redis Cache-Aside (`caller_id -> guardian_id`). Include Swagger annotations (`go-fiber-swagger` / swaggo) on every HTTP endpoint.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

## Acceptance Criteria
- [ ] Go Fiber 5-layer structure (`handler`, `service`, `repository`, `domain`, `infra/middleware`) initialized under `backend-go/` with `go.mod` and healthcheck route.
- [ ] `_bn_token` / JWT middleware (`jwtmid`) authenticates `Guardian` requests and rejects missing/invalid/cross-household tokens (anti-IDOR).
- [ ] `POST /v1/guardian/seniors/phones` and `GET /v1/guardian/seniors/phones` normalize Thai/E.164 phone numbers, enforce max 2 numbers per `Guardian` household and 1:1 unique binding across households, and populate Redis Cache-Aside (`caller_id -> guardian_id`).
- [ ] Every HTTP endpoint includes `go-fiber-swagger` / swaggo annotations (`@Summary`, `@Tags`, `@Accept`, `@Produce`, `@Param`, `@Success`, `@Failure`, `@Router`).
- [ ] Tested via outermost Go Fiber HTTP boundary (`app.Test`) with TDD and passes `go test -v -race ./...`.
