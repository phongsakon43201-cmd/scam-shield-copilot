# Decision 4: FairUseQuota (25 min/month per Household & Grace Finish)

- **Status:** closed
- **Type:** wayfinder:grilling
- **Blocked by:** Decision 1 (`01-sip-caller-identification.md`)

## Question

ควรนับ `FairUseQuota` 25 นาที/เดือน ต่อบ้านหรือต่อเบอร์ และเมื่อครบ 25 นาทีกลางสายควรจัดการอย่างไร?

## Decision

1. **Per-Household Billing Unit:** นับโควตา **25 นาที/เดือน ต่อบ้าน (`Guardian` household)** รวมวินาทีจริง (ไม่ใช่นับต่อเบอร์ `ProtectedSenior` เพื่อให้สอดคล้องกับแพ็กเกจ 149 บาท/บ้าน)
2. **Pre-Call Check + Soft-Cap Grace Finish:**
   - ตรวจสอบโควตาใน Redis ก่อนเริ่ม `ScreenedCall` ใหม่: หากโควตาหมด (`0`) ให้ปฏิเสธสายใหม่ตั้งแต่หน้าด่าน
   - หากโควตาหมด **ระหว่างสายที่กำลังคุยอยู่** ให้ปล่อยจบสายนั้นด้วย **Soft Cap / Grace Finish สูงสุด +5 นาที** (เพื่อไม่ตัดการป้องกันกลางคันขณะที่มิจฉาชีพกำลังหลอก)
3. **Quota Threshold Notifications:** ส่ง LINE Notification แจ้ง `Guardian` เมื่อใช้โควตาครบ **80% (20 นาที)** และ **100% (25 นาที)** พร้อมปุ่มอัปเกรดเป็นแพ็กเกจ Plus (60 นาที) หรือเติมนาทีเพิ่ม
