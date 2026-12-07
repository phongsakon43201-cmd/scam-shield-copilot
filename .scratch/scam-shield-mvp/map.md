# Wayfinder Map: Scam-Shield Co-Pilot MVP

## Destination

สเปก MVP ระบบ **Scam-Shield Co-Pilot** (B2C ครอบครัว 10–20 บ้านแรกสำหรับ Validation 14 วัน) บน Botnoi Go Fiber 5 ชั้น + MongoDB/Redis + S3/SQS/SSE + FastAPI + PDPA ม.26 + โควตา 25 นาที/เดือน โดยตัด B2B2C ธนาคาร/ค่ายมือถือ และตลาดอาเซียนไว้ใน Out of scope

## Notes

- **ช่องทางรับเสียง MVP:** ใช้ **SIP 3-Way Call Bridge** (ผู้สูงอายุตั้งเบอร์บอทเป็นปุ่มโทรด่วน) แทนการสร้าง Native App ดักเสียงในเครื่อง
- **มาตรฐานโดเมนและเอกสาร:** อัปเดต [GLOSSARY.md](../../GLOSSARY.md) และ `docs/adr/` แบบ single-context เมื่อมีการตัดสินใจใหม่
- **คำศัพท์ตั้งต้น:** `Guardian`, `ProtectedSenior`, `VoiceProfile`, `ScreenedCall`, `FairUseQuota`

## Decisions so far

- **ช่องทางรับเสียง MVP (SIP 3-Way Call Bridge):** ใช้ SIP 3-Way Call Bridge โดยให้ `ProtectedSenior` ตั้งเบอร์บอทเป็นปุ่มโทรด่วนบนเครื่อง แทนการสร้าง Native App ดักเสียงในเครื่อง
- [SIP Caller Identification & Edge Quota Guard](tickets/01-sip-caller-identification.md): ผูก Caller ID (E.164) ใน Redis แบบ 1:1 Unique กับ `Guardian` (สูงสุด 2 เบอร์/บ้าน) และวางสายทันทีหน้าด่านหากไม่พบเบอร์ก่อนเข้า GenSub
- [PDPA ม.26, VoiceProfile & Zero Raw Call Retention](tickets/02-pdpa-voice-profile-retention.md): ประมวลผลเสียงสายแบบ stream ไม่เก็บเสียงดิบใน S3; สร้าง `VoiceProfile` เสียงลูกหลานแบบ opt-in PDPA ม.26 แล้วลบไฟล์ต้นแบบ 30 วิทันที พร้อมปุ่ม Right to Erasure
- [Real-Time Scam Intervention & Alerts](tickets/03-realtime-intervention-and-alerts.md): แยก 2 ระดับ — Medium ส่ง SSE ให้ `Guardian` อย่างเดียว; High/Critical เล่นเสียง `.mp3` เข้าสายทันที (Cooldown 30 วิ) + SSE + LINE Push ผ่าน SQS
- [FairUseQuota 25 นาที/เดือน & Grace Finish](tickets/04-fair-use-quota.md): นับ 25 นาที/เดือน ต่อบ้าน `Guardian` เช็กก่อนรับสายใน Redis, หมดกลางสายให้ Grace Finish สูงสุด +5 นาที พร้อมแจ้ง LINE ที่ 80% (20 นาที) และ 100% (25 นาที)
- [14-Day B2C Validation Metrics](tickets/05-validation-14-day-metrics.md): Activation `>= 70%`, Latency `<= 3 วิ`, Hang-up `>= 80%`, False Positive `<= 5%`, และ Real Paid WTP `>= 40%` (วัดจากการจ่ายเงิน/ผูกชำระจริง)

## Not yet specified

*(ไม่มีหัวข้อค้าง — Decision Tickets ทั้ง 5 ใบปิดครบแล้ว พร้อมเข้าสู่ Phase 2 `/prototype` หรือ Phase 3 `/to-spec` → `/to-tickets`)*

## Out of scope

- B2B2C ธนาคาร / ค่ายมือถือ
- ตลาดอาเซียน / หลายภาษา (นอกเหนือจากภาษาไทยสำหรับ MVP 14 วัน)
- Native App ดักเสียงในเครื่องผู้สูงอายุ
