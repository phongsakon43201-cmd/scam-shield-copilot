# Retrospective: Production Integrations

## What worked

- The existing CI workflow already runs the Go race suite, build, Swagger drift check, FastAPI tests, Locust syntax check, and frontend typecheck/tests/build.
- Tests at service and repository seams made deletion-error propagation, cache TTL/invalidation, LINE profile persistence, and audio forwarding observable without external services.
- The Compose stack built and passed its health checks; a 30-second Locust run recorded 3,089 requests at 118.22 RPS, p50 51 ms, p95 74 ms, p99 110 ms, and 0 failures.

## Gaps caught by the two-axis review

- **Standards:** shutdown listened only for SIGINT; PDPA S3/cache deletion errors were discarded; notification lookup/delivery lived in the repository transport adapter; alert dedupe was an unbounded process-local map.
- **Spec compliance:** there was no authenticated LINE binding endpoint; Guardian/VoiceProfile cache-aside behavior was missing; BOTNOI did not receive the consented sample audio; README lacked verified Compose-stack load metrics and a reproducible headless Locust invocation.
- Existing CI caught none of these until the review because the affected paths had no corresponding tests or were not exercised by a stack benchmark.

## Guardrails for the next milestone

1. Keep regression tests in CI for every external deletion/invalidation error path and every cache-aside adapter's TTL and write invalidation.
2. Add a reviewer checklist item for service/repository ownership, bounded idempotency, and signal cancellation; use tests for mechanical behavior and reserve standards text for architecture judgment.
3. Add an opt-in Compose smoke/load job on a runner with Docker Engine, reporting stack metrics separately from in-memory fallback metrics.
4. Keep the documented Locust command beside the benchmark results and update both together when the scenario or test duration changes.
