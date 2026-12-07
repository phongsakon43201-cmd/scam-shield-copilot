# 02: FastAPI Thai Scam Scoring & Zero-Retention Contract

**What to build:** Build the stateless Python FastAPI AI service (`ai-fastapi/`) exposing Thai utterance scam risk scoring (`POST /ai/score-utterance`) and `VoiceProfile` `.mp3` warning synthesis (`POST /ai/voice-profile/synthesize`) with legitimate bank/hospital/police dampening (`FP <= 5%`) and strict zero raw call audio disk/S3 persistence.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

## Acceptance Criteria
- [ ] `POST /ai/score-utterance` scores Thai utterances using the validated `prototype/scam-state-machine` thresholds (`LOW < 25`, `MEDIUM 25–49`, `HIGH 50–74`, `CRITICAL >= 75`) with legitimate bank/hospital/police dampening signals.
- [ ] `POST /ai/voice-profile/synthesize` accepts a transient 30-second sample payload in memory and returns synthesized warning `.mp3` bytes/metadata without writing raw audio to disk.
- [ ] Automated test corpus covering scam phrases vs legitimate bank/hospital/police calls verifies False Positive Rate `<= 5%` (0 false HIGH/CRITICAL escalations on legitimate corpus).
- [ ] Tested via outermost FastAPI `TestClient` boundary with TDD and passes `pytest -v`.
