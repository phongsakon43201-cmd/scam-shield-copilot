## Summary

```mermaid
sequenceDiagram
    participant Guardian
    participant API as Go API / service
    participant Repo as Mongo + Redis adapters
    participant Queue as SQS + LINE
    participant AI as FastAPI + BOTNOI
    Guardian->>API: PUT /v1/guardian/line-profile (JWT)
    API->>Repo: persist LINE ID and invalidate Guardian cache
    Queue->>API: consume alert
    API->>Repo: SETNX idempotency claim with TTL
    API->>Queue: resolve Guardian and push LINE alert
    Guardian->>API: consented voice sample
    API->>AI: forward transient sample audio
```

Adds graceful SIGINT/SIGTERM cancellation, propagates PDPA deletion failures, binds Guardian LINE recipients, adds five-second Guardian/VoiceProfile cache-aside, removes the SQS worker's unbounded process-local dedupe map, and forwards sample audio to BOTNOI.

## Evidence

- **Before:** Two-axis review found ignored S3/cache deletion errors, no Guardian LINE binding endpoint, an unbounded alert dedupe map, and FastAPI receiving the sample S3 key bytes instead of the audio sample.
  **After:** `go test -count=1 -v -race ./...` and `go build ./...` pass; generated Swagger documents `/v1/guardian/line-profile`; FastAPI reports 14 passed; frontend typecheck, 43 tests, and build pass; `git ls-files ".env*"` lists only `.env.example`.
- **Load benchmark:** Existing standalone fallback observation is 1,695 requests, p95 2,000 ms, 59.07 RPS, and 0% errors. `docker info` could not connect to Docker Engine, so the MongoDB/Redis/FastAPI/Go Compose benchmark was not run and has no Compose metrics.
- **Open environment caveat:** Compose-stack load verification remains outstanding until Docker Engine is available.

## Merge Danger

**Door:** Two-way

The changes are reversible application code and generated API documentation; no schema migration is introduced.

**Blast Radius:** Backend

Alert delivery, Guardian profile updates, cache behavior, voice-profile synthesis/erasure, and shutdown lifecycle are affected. Compose integration performance remains unverified because Docker Engine is offline.
