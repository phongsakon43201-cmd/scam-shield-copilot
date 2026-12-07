# Glossary — Scam-Shield Co-Pilot

คำศัพท์โดเมนกลาง (Ubiquitous Language) สำหรับระบบ Scam-Shield Co-Pilot

- **Guardian**: ลูกหลานผู้จ่ายเงินและเจ้าของเสียงโคลน (เลี่ยงคำว่า `user` / `account`) ทำหน้าที่รับการแจ้งเตือนแบบเรียลไทม์ (SSE / LINE), อนุมัติความยินยอมตาม PDPA ม.26 และจัดการโควตากับรายชื่อ `ProtectedSenior`
- **ProtectedSenior**: ผู้สูงอายุผู้รับสายที่ได้รับการคุ้มครองผ่านปุ่มโทรด่วนไปยัง SIP 3-Way Call Bridge (เลี่ยงคำว่า `elderly` / `patient`)
- **VoiceProfile**: โมเดลเสียงโคลนส่วนตัวของ `Guardian` (จากตัวอย่างเสียง 30 วินาทีที่ได้รับความยินยอมโดยชัดแจ้งตาม PDPA ม.26) ใช้สร้างไฟล์เสียงเตือน `.mp3` เพื่อเปิดเตือน `ProtectedSenior` ระหว่างสายหลอกลวง โดยลบไฟล์เสียงต้นแบบจาก S3 ทันทีหลังสร้างเสร็จ และรองรับการลบถาวร (Right to Erasure) ทุกเมื่อ
- **ScreenedCall**: สายที่ `ProtectedSenior` เปิดคัดกรองแบบ **Trigger-Only** ผ่าน SIP 3-Way Call Bridge เพื่อตรวจจับความเสี่ยงการหลอกลวงแบบเรียลไทม์ บันทึกผลคัดกรอง และคำนวณการใช้โควตา
- **FairUseQuota**: โควตานาทีคัดกรองรายเดือนสำหรับแผน B2C MVP ที่ **25 นาที/เดือน ต่อบ้าน `Guardian`** (เลี่ยงคำว่า `credit` / `balance`) เช็กก่อนรับสายใน Redis และรองรับ Soft-Cap Grace Finish สูงสุด +5 นาทีกลางสาย
