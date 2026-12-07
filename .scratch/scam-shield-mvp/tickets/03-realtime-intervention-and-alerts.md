# Decision 3: Real-Time Scam Intervention, Cooldown & Multi-Channel Alerts

- **Status:** closed
- **Type:** wayfinder:grilling
- **Blocked by:** Decision 1 (`01-sip-caller-identification.md`), Decision 2 (`02-pdpa-voice-profile-retention.md`)

## Question

เมื่อระบบตรวจพบความเสี่ยงหลอกลวงระหว่าง `ScreenedCall` ควรแทรกแซง `ProtectedSenior` และแจ้งเตือน `Guardian` อย่างไร?

## Decision

1. **Tiered Intervention (2 ระดับ):**
   - **Medium:** ส่งแจ้งเตือนแบบเรียลไทม์ผ่าน **SSE** ไปยัง `Guardian` อย่างเดียว (ไม่แทรกเสียงเข้าสาย เพื่อลด False Positive รบกวนสายจริง เช่น ธนาคาร/โรงพยาบาล)
   - **High / Critical:** เล่นไฟล์เสียงเตือน `.mp3` (`VoiceProfile` ของ `Guardian`) เข้าสู่ SIP 3-Way Call Bridge ทันทีโดยอัตโนมัติ (ไม่รอลูกกดยืนยัน) + ส่ง **SSE Critical Alert** + ส่ง **LINE Push Alert ผ่าน SQS** ไปยัง `Guardian`
2. **Audio Cooldown:** กำหนด **Cooldown 30 วินาที** ต่อการเล่นเสียงเตือนเข้าสาย 1 ครั้ง เพื่อป้องกันการเล่นเสียงแทรกซ้อนถี่เกินไป
