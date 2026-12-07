# Decision 1: SIP Caller Identification & Edge Quota Guard

- **Status:** closed
- **Type:** wayfinder:grilling
- **Blocked by:** none

## Question

เมื่อ `ProtectedSenior` กดปุ่มโทรด่วนดึงบอทเข้าสาย 3 ทาง ระบบควรระบุตัวตนบ้าน/ผู้สูงอายุอย่างไร?

## Decision

1. **ใช้ Caller ID (E.164)** ของ `ProtectedSenior` ที่ลงทะเบียนไว้ ผูกแบบ **1:1 Unique** กับ `Guardian` และแคช `caller_id (E.164) -> guardian_id` ใน **Redis**
2. **1 บ้านผูกได้สูงสุด 2 เบอร์** (เช่น เบอร์มือถือ + เบอร์บ้านของ `ProtectedSenior`) โดยแต่ละเบอร์ยังคงผูกแบบ 1:1 Unique กับ `Guardian`
3. **Edge Rejection:** หาก Caller ID ไม่ตรงกับเบอร์ที่ลงทะเบียน ให้วางสายทันทีตั้งแต่หน้าด่านก่อนส่งเข้า GenSub / Go Fiber pipeline เพื่อป้องกันการดูดโควตาและลดต้นทุน
