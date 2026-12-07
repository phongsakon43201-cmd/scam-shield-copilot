# Decision 2: PDPA ม.26 Consent, VoiceProfile & Zero Raw Call Retention

- **Status:** closed
- **Type:** wayfinder:grilling
- **Blocked by:** none

## Question

ในช่วง MVP 14 วัน ควรจัดการเสียงสนทนาใน S3 และข้อมูล `VoiceProfile` ภายใต้ PDPA ม.26 อย่างไร?

## Decision

1. **Zero Raw Call Audio Retention:** ประมวลผลเสียงสนทนาในสาย 3 ทางแบบ stream/RAM ชั่วคราวเท่านั้น ห้ามเก็บไฟล์เสียงสนทนาดิบลง S3; บันทึกเฉพาะ metadata, ผลคะแนนความเสี่ยง, และ transcript ที่ปกปิด PII แล้ว
2. **`VoiceProfile` (Opt-in PDPA ม.26):** คงฟีเจอร์เสียงเตือนของ `Guardian` ไว้ใน MVP 14 วัน เพื่อพิสูจน์สมมติฐานหลัก ("เสียงลูกหลานทำให้ผู้สูงอายุยอมวางสายทันทีหรือไม่") โดยต้องได้รับความยินยอมโดยชัดแจ้งตาม PDPA ม.26 ก่อนสร้าง
3. **Immediate Deletion & Right to Erasure:** ลบไฟล์เสียงต้นแบบ 30 วินาทีของ `Guardian` ออกจาก S3 **ทันที** หลังสร้าง `VoiceProfile` และไฟล์เสียงเตือน `.mp3` เสร็จ พร้อมมีปุ่มลบถาวร (Right to Erasure) ให้ `Guardian` กดลบ `VoiceProfile` และ `.mp3` ได้ทุกเมื่อ
