# Decision 5: 14-Day B2C Validation Metrics (10–20 Households)

- **Status:** closed
- **Type:** wayfinder:grilling
- **Blocked by:** Decision 3 (`03-realtime-intervention-and-alerts.md`), Decision 4 (`04-fair-use-quota.md`)

## Question

เกณฑ์ชี้วัด Go/No-Go ของ 10–20 บ้านแรกในช่วง Validation 14 วันควรยึดชุดไหน?

## Decision

วัดผลครบ 3 แกนหลักจาก telemetry ของ `ScreenedCall` และการจ่ายเงินจริง:
1. **Activation:** `>= 70%` ของบ้านที่สมัครสามารถตั้งปุ่มโทรด่วน + สร้าง `VoiceProfile` + ทดสอบสายแรกสำเร็จ
2. **Intervention Latency, Effectiveness & False Positive Guard:**
   - End-to-End Latency (ตั้งแต่คำสำคัญเสี่ยงจนเสียงเตือน/SSE ออก) `<= 3 วินาที`
   - `>= 80%` ของสายระดับ High/Critical ที่เล่นเสียงเตือน `ProtectedSenior` ยอมวางสายทันที/ไม่โอนเงิน
   - **False Positive Rate `<= 5%`** (สายปกติที่โดนเสียงเตือนแทรกผิดพลาด) เพื่อไม่ให้ผู้สูงอายุรำคาญจนเลิกใช้
3. **Real Paid WTP:** `>= 40%` ของ 10–20 บ้านแรกยอมจ่ายเงินต่อจริงหลังครบ 14 วัน (วัดจาก **การโอนเงินจริง/ผูกชำระเงินจริง** ไม่ใช่แค่ตอบแบบสอบถาม)
