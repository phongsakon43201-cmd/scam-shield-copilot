## Summary

```text
Unauthenticated first visit
  LandingScreen -> POST /v1/waitlist -> validated, rate-limited, idempotent storage
  Start trial -> Setup 1 -> Setup 2 -> Home

/admin/pilot -> OTP session -> GET /v1/validation/summary
  -> Go / Pivot / Kill gates for activation, call safety, and paid WTP
```

Two-axis review fixes: the spec review found and closed the local OTP flow gap by showing the API's development code in Thai; the standards review centralized the 403 response and typed waitlist contact kinds and values, with JSON/BSON contract coverage.

## Evidence

- **Before:** no public landing and waitlist flow or founder validation dashboard.
  **After:** Go race suite: 47 PASS across 9 packages; `go build ./...` passed; Swagger generation and drift check passed; Python: 14 tests passed; frontend: 61 tests across 9 files passed, with typecheck and production build passed; Render YAML parsed; tracked environment audit found only `.env.example`.

## Merge Danger

**Door:** two-way

Revert the commit to remove these changes.

**Blast Radius:** cross-system

Touches public and authenticated routes, first-visit navigation, environment configuration, and the validation dashboard.
