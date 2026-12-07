# 04: PDPA ม.26 Consent, `VoiceProfile` Synthesis, Immediate S3 Sample Deletion & Right to Erasure

**What to build:** Implement `POST /v1/guardian/voice-profile` and `DELETE /v1/guardian/voice-profile` in `backend-go/` enforcing explicit PDPA Section 26 consent, transient 30-second sample upload to S3 -> FastAPI `.mp3` synthesis -> guaranteed immediate S3 deletion of the raw 30s sample (on success or error), and permanent Right to Erasure across repository, Redis, and S3. Include `go-fiber-swagger` annotations on every endpoint.

**Blocked by:** 01: Go Fiber 5-Layer Skeleton, `_bn_token`/JWT Auth & `ProtectedSenior` E.164 Registration; 02: FastAPI Thai Scam Scoring & Zero-Retention Contract

**Status:** ready-for-agent

## Acceptance Criteria
- [ ] Rejects `VoiceProfile` creation unless explicit PDPA Section 26 consent is recorded (`400`/`422`).
- [ ] Uploads 30s sample to S3 transiently, calls FastAPI synthesis client, stores `.mp3` key + `VoiceProfile` metadata, and deletes the raw 30s sample from S3 immediately (verified on both success and synthesis-error paths).
- [ ] `DELETE /v1/guardian/voice-profile` permanently removes `VoiceProfile` metadata, cached entries, and synthesized `.mp3` from S3 (Right to Erasure) with anti-IDOR ownership check.
- [ ] Every endpoint includes `go-fiber-swagger` annotations.
- [ ] Tested via Go Fiber `app.Test` boundary and passes `go test -v -race ./...`.
