export interface SeniorsScreenProps {
  onCompleted?: () => void;
  isSetupMode?: boolean;
}

export function SeniorsScreen({
  onCompleted,
  isSetupMode = false,
}: SeniorsScreenProps) {
  return (
    <section aria-label="ตั้งค่าเบอร์ผู้สูงอายุและปุ่มโทรด่วน" className="card">
      <h2>
        {isSetupMode
          ? "ขั้นตอนที่ 2: เบอร์ผู้สูงอายุและปุ่มโทรด่วนเลข 1"
          : "เบอร์ผู้สูงอายุและคู่มือปุ่มโทรด่วน"}
      </h2>
      <p>
        เพิ่มเบอร์มือถือของคุณพ่อคุณแม่ได้สูงสุด 2 เบอร์ต่อครอบครัว
        เพื่อให้ระบบช่วยดูแลทันทีเมื่อท่านกดโทรด่วนเข้ามา
      </p>
      <div className="senior-guide">
        <p className="senior-guide-title">คู่มือสำหรับผู้สูงอายุ: ตั้งปุ่มโทรด่วนเลข 1</p>
        <p className="senior-guide-step">1. เปิดแอปโทรศัพท์ แล้วกดค้างที่เลข 1</p>
        <p className="senior-guide-step">2. เลือกเบอร์ “ผู้ช่วยกันมิจฉาชีพ”</p>
      </div>
      {isSetupMode && onCompleted && (
        <button
          type="button"
          className="btn btn-primary"
          onClick={onCompleted}
        >
          เริ่มใช้งานหน้าเฝ้าระวัง
        </button>
      )}
    </section>
  );
}
