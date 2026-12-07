# 05: Real-Time `ScreenedCall` Risk State Machine, 30s Cooldown, Go Fiber SSE & SQS LINE Push

**What to build:** Implement `POST /v1/sip/utterance` and `GET /v1/guardian/alerts/stream` (Go Fiber SSE under `jwtmid`) wiring FastAPI scoring into the validated Risk State Machine: `LOW` (log only), `MEDIUM` (SSE warning to `Guardian` only, no audio injection), `HIGH`/`CRITICAL` (return `.mp3` audio inject directive + enforce 30-second Redis Cooldown + broadcast SSE Critical Alert + enqueue SQS LINE Push Alert). Include `go-fiber-swagger` annotations on every endpoint.

**Blocked by:** 02: FastAPI Thai Scam Scoring & Zero-Retention Contract; 03: SIP Inbound Edge Guard & `FairUseQuota` (25 min + Soft-Cap Grace +5 min); 04: PDPA ม.26 Consent, `VoiceProfile` Synthesis, Immediate S3 Sample Deletion & Right to Erasure

**Status:** ready-for-agent

## Acceptance Criteria
- [ ] `MEDIUM` risk emits SSE alert to the owning `Guardian` stream without instructing audio injection.
- [ ] `HIGH`/`CRITICAL` risk emits SSE Critical Alert + SQS LINE Push Alert and instructs `.mp3` playback only when the 30-second cooldown is inactive (re-arming cooldown to 30s).
- [ ] Zero raw call audio is ever persisted to S3; only PII-masked transcript snippets and risk metadata are stored.
- [ ] Every endpoint includes `go-fiber-swagger` annotations.
- [ ] Concurrent SSE fan-out and utterance ingestion pass `go test -v -race ./...`.
