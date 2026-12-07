# Specification: Scam-Shield Co-Pilot MVP (14-Day B2C Validation)

- **Label:** `triage:ready-for-agent`
- **Wayfinder Map:** [map.md](map.md)
- **Domain Glossary:** [GLOSSARY.md](../../GLOSSARY.md)
- **Prototype Reference:** branch `prototype/scam-state-machine` (commit `3d1eb74`, `.scratch/scam-shield-mvp/prototype-scam-state-machine.html`)

## Problem Statement

ผู้สูงอายุในครอบครัวไทยตกเป็นเป้าหมายหลักของมิจฉาชีพทางโทรศัพท์ที่อ้างเป็นตำรวจ พนักงานธนาคาร หรือเจ้าหน้าที่รัฐเพื่อข่มขู่ให้โอนเงินหรือห้ามบอกลูกหลาน ขณะที่ลูกหลาน (`Guardian`) มักติดประชุมหรือขับรถจึงรับรู้เหตุการณ์ไม่ทัน ส่วนการสร้างแอป Native บน iOS/Android เพื่อดักเสียงในเครื่องติดข้อจำกัดของระบบปฏิบัติการและใช้งานยากเกินไปสำหรับผู้สูงอายุในวินาทีตกใจ

## Solution

ระบบ **Scam-Shield Co-Pilot** สำหรับครอบครัว B2C (10–20 บ้านแรกเพื่อ Validation 14 วัน) ใช้ **SIP 3-Way Call Bridge** โดยให้ `ProtectedSenior` กดปุ่มโทรด่วนดึงบอทเข้าสาย 3 ทางแบบ **Trigger-Only** (`ScreenedCall`):
- ตรวจสอบตัวตนผู้โทรจาก **Caller ID (E.164)** ผ่าน Redis Cache-Aside (`1:1 Unique` กับ `Guardian`, สูงสุด 2 เบอร์/บ้าน) และปฏิเสธเบอร์แปลกทันทีหน้าด่าน
- ประมวลผลเสียงสนทนาแบบ stream ชั่วคราว (Zero Raw Call Audio Retention ใน S3) และให้คะแนนความเสี่ยงแบบเรียลไทม์ผ่าน Python FastAPI
- แยกการแทรกแซงเป็น 2 ระดับ: **Medium** ส่ง SSE เตือน `Guardian` เงียบๆ; **High/Critical** เล่นไฟล์เสียงเตือน `.mp3` ที่สร้างจาก `VoiceProfile` ของลูกหลานเข้าสาย 3 ทางทันที (Cooldown 30 วินาที) พร้อม SSE Critical Alert และ LINE Push Alert ผ่าน AWS SQS
- ควบคุมต้นทุนด้วย `FairUseQuota` **25 นาที/เดือน ต่อบ้าน `Guardian`** (เช็กก่อนรับสายใน Redis, Soft-Cap Grace Finish สูงสุด +5 นาทีกลางสาย, แจ้ง LINE ที่ 80% / 100% พร้อมปุ่มอัปเกรด/เติมเงินผ่าน Stripe)

## User Stories

1. As a `Guardian`, I want to register up to 2 E.164 phone numbers for my `ProtectedSenior` (e.g., mobile + landline), so that my parent can pull the bot into a 3-way call with a single speed-dial tap.
2. As a `Guardian`, I want each registered phone number to bind uniquely 1:1 to my household and reject unregistered Caller IDs at the SIP edge, so that strangers cannot drain my `FairUseQuota`.
3. As a `Guardian`, I want to give explicit PDPA Section 26 consent and upload a 30-second voice sample to generate a `VoiceProfile` and warning `.mp3`, so that my `ProtectedSenior` hears my own voice warning them during a scam call.
4. As a `Guardian`, I want the raw 30-second voice sample deleted from S3 immediately after `VoiceProfile` and `.mp3` generation, and a permanent Right to Erasure action to delete my `VoiceProfile` and `.mp3` at any time, so that my biometric data is protected.
5. As a `ProtectedSenior`, I want my call audio to be processed transiently in memory without storing raw call recordings in S3, so that my private conversations remain confidential.
6. As a `ProtectedSenior`, I want normal calls from banks, hospitals, or legitimate police appointments to stay uninterrupted (False Positive Rate `<= 5%`), so that I am not annoyed into abandoning the service.
7. As a `Guardian`, I want to receive a quiet real-time SSE alert when a `ScreenedCall` reaches `MEDIUM` risk without injecting audio into the call, so that I can monitor borderline calls without causing false alarms.
8. As a `ProtectedSenior`, I want the bot to automatically inject my `Guardian`'s `.mp3` warning into the 3-way call within `<= 3 seconds` when `HIGH` or `CRITICAL` scam patterns occur, so that I stop and hang up before transferring money.
9. As a `ProtectedSenior`, I want a 30-second audio cooldown between warning playbacks, so that repeated alerts do not talk over each other during the call.
10. As a `Guardian`, I want to receive both an SSE Critical Alert and a LINE Push Alert via SQS when a `ScreenedCall` hits `HIGH` or `CRITICAL` risk, so that I am notified even when my browser/SSE screen is closed.
11. As a `Guardian`, I want my household's `FairUseQuota` tracked at 25 minutes/month in Redis and checked before admitting a new `ScreenedCall`, so that my monthly cost stays predictable.
12. As a `ProtectedSenior`, I want an active `ScreenedCall` that hits the 25-minute limit mid-call to continue under a Soft-Cap Grace Finish (up to +5 minutes) rather than cutting off abruptly, so that protection never drops mid-scam.
13. As a `Guardian`, I want LINE notifications at 80% (20 minutes) and 100% (25 minutes) usage with a Stripe upgrade/top-up link (Plus 60-minute plan or minute pack), so that I can extend protection before running out.
14. As a `Guardian`, I want Stripe payment webhooks processed idempotently, so that duplicate webhook deliveries never double-credit my `FairUseQuota`.
15. As a product operator running the 14-day validation, I want masked `ScreenedCall` telemetry (activation, end-to-end latency, risk tier, audio injection count, hang-up outcome, and real paid conversion), so that I can evaluate Go/No-Go against the 14-day thresholds.

## Implementation Decisions

- **Backend Stack & 5-Layer Go Fiber Architecture:** Build the Go backend following Botnoi's 5-layer pattern (Handler / Transport -> Service / Usecase -> Repository -> Domain / Model -> Infrastructure / Middleware) with MongoDB as system of record, Redis Cache-Aside for hot lookups (`caller_id -> guardian_id`, `FairUseQuota`, audio cooldown), and `_bn_token` / JWT auth middleware (`jwtmid`) enforcing household ownership (anti-IDOR) on all `Guardian` routes.
- **SIP 3-Way Call Bridge & Edge Guard:** On inbound SIP webhook/session start, normalize Caller ID to E.164 and check Redis (`caller_id -> guardian_id`, max 2 unique numbers per `Guardian` household) and remaining `FairUseQuota`. Reject unregistered numbers or exhausted households (`remaining <= 0`) immediately before entering GenSub / AI scoring.
- **Risk State Machine & Intervention Rules (validated in `prototype/scam-state-machine` @ `3d1eb74`):**
  ```text
  States (Call): IDLE -> ACTIVE -> GRACE (when quotaUsedSec >= 1500 mid-call, max +300s) -> ENDED | REJECTED
  States (Risk): score = clamp(0, 100, score + delta)
    LOW      : score < 25  -> log only
    MEDIUM   : 25 <= score < 50 -> SSE warning to Guardian (no audio injection)
    HIGH     : 50 <= score < 75 -> SSE + SQS LINE Push + play .mp3 if cooldownRemainingSec == 0 (set cooldown = 30s)
    CRITICAL : score >= 75      -> SSE + SQS LINE Push + play .mp3 if cooldownRemainingSec == 0 (set cooldown = 30s)
  Quota Alerts: emit SQS LINE alert once at >= 80% (1200s) and once at >= 100% (1500s, include Plus 60-min / top-up CTA).
  ```
- **Python FastAPI AI Service:** Expose stateless HTTP endpoints for Thai utterance scam risk scoring (including legitimate bank/hospital/police dampening signals to keep `FP <= 5%`) and `VoiceProfile` `.mp3` synthesis. Keep raw call audio strictly in transient memory; never persist raw call recordings to S3 or disk.
- **PDPA Section 26 & S3 Lifecycle:** Require recorded explicit consent before accepting a `Guardian` 30-second voice sample. Upload sample to S3 only transiently for synthesis, delete the raw 30-second sample immediately upon `.mp3` completion (or synthesis failure), store only the synthesized warning `.mp3` and `VoiceProfile` metadata, and support hard-delete Right to Erasure across MongoDB, Redis, and S3.
- **Async Alerts & Streaming:** Use Go Fiber SSE for live `Guardian` dashboard alerts (guarded by `_bn_token`/JWT middleware and safe under `go test -race`) and AWS SQS workers for durable LINE Push Alerts (High/Critical scam alerts and 80%/100% quota alerts).
- **Stripe Billing & Webhook Idempotency:** Record processed Stripe `event.id` in MongoDB with a unique index before incrementing `FairUseQuota` for Plus (60 min) upgrades or minute top-ups, guaranteeing at-most-once quota credit on webhook retries.
- **14-Day Validation Telemetry:** Persist PII-masked `ScreenedCall` summaries (no raw audio, masked transcripts) capturing activation milestones, utterance-to-intervention latency (`<= 3s` target), false-positive feedback, and real paid conversion (`>= 40%` WTP target).

## Testing Decisions

- **Good tests verify external behavior at the outermost boundary, never internal implementation details.** Refactoring internal services or repositories must not break tests as long as HTTP/SSE/webhook contracts hold.
- **Seam 1 — Go Fiber HTTP & SSE Boundary (`go-fiber-unittest` / `app.Test` + `go test -race`):** Test all public HTTP and SSE endpoints end-to-end through `_bn_token`/JWT middleware, handlers, services, and repositories, stubbing only external infrastructure edges (SIP Bridge, AWS S3, AWS SQS, Stripe API, FastAPI HTTP client). Covers anti-IDOR auth, Caller ID edge rejection, Risk State Machine + 30s Cooldown, `FairUseQuota` + Soft-Cap Grace +5 min, PDPA ม.26 consent/immediate deletion/Right to Erasure, concurrent SSE fan-out under `-race`, and Stripe webhook idempotency.
- **Seam 2 — Python FastAPI HTTP Boundary (`pytest` + `TestClient`):** Test FastAPI scoring and synthesis endpoints directly, asserting Thai scam detection, legitimate bank/hospital/police false-positive dampening (`<= 5%`), and zero raw audio persistence.
- **Seam 3 — Load & Latency Probe (`Locust` on `Podman` Compose):** Run during final integration/pre-validation to verify end-to-end intervention latency `<= 3s` and concurrency safety across Go Fiber + FastAPI + MongoDB + Redis.

## Out of Scope

- B2B2C bank or telecom carrier integrations
- ASEAN multi-language expansion (MVP is Thai only)
- Native iOS/Android call-interception mobile apps

## Further Notes

- Prototype artifact preserved on branch `prototype/scam-state-machine` (`3d1eb74`), kept out of `main` per `/prototype` rules.
- Every implementation ticket must follow TDD (`tdd`) against the confirmed outermost seams and pass `go test -race` / `pytest` before `code-review`.
