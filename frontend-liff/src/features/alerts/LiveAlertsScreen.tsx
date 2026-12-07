export interface LiveAlertsScreenProps {
  seniorPhone?: string;
  seniorName?: string;
}

export function LiveAlertsScreen({
  seniorPhone,
  seniorName = "คุณพ่อคุณแม่",
}: LiveAlertsScreenProps) {
  const telHref = seniorPhone ? `tel:${seniorPhone}` : "tel:";

  return (
    <section aria-label="เฝ้าระวังสายสนทนาแบบสด">
      <div className="alert-banner calm" role="status">
        <h2>สายนี้ปกติ ปลอดภัย</h2>
        <p>ระบบกำลังดูแลสายของ{seniorName}อยู่เงียบๆ ไม่รบกวนการสนทนา</p>
      </div>

      <div className="card" style={{ marginTop: "14px" }}>
        <h2>ข้อความถอดเสียงล่าสุด</h2>
        <p>ยังไม่มีสายสนทนาที่กำลังเฝ้าระวังในขณะนี้ ข้อมูลส่วนตัวจะถูกซ่อนอัตโนมัติ</p>
      </div>

      <div className="sticky-dock" style={{ marginTop: "14px" }}>
        <a href={telHref} className="btn btn-danger">
          โทรหาท่านทันที
        </a>
      </div>
    </section>
  );
}
