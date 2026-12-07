export interface OnboardingScreenProps {
  onCompleted?: () => void;
  isSetupMode?: boolean;
}

export function OnboardingScreen({
  onCompleted,
  isSetupMode = false,
}: OnboardingScreenProps) {
  return (
    <section aria-label="ยืนยันตัวตนและสร้างเสียงเตือน" className="card">
      <h2>
        {isSetupMode
          ? "ขั้นตอนที่ 1: ยืนยันตัวตนและสร้างเสียงเตือนของคุณ"
          : "จัดการเสียงเตือนของคุณ"}
      </h2>
      <p>
        เสียงของคุณจะช่วยเตือนคุณพ่อคุณแม่ทันทีหากมีสายหลอกลวงระหว่างคุย
        ระบบจะลบไฟล์เสียงต้นฉบับทิ้งทันทีหลังสร้างเสียงเตือนเสร็จ
      </p>
      {onCompleted && (
        <button
          type="button"
          className="btn btn-primary"
          onClick={onCompleted}
        >
          {isSetupMode ? "ถัดไป: ตั้งค่าเบอร์ผู้สูงอายุ" : "บันทึกและกลับหน้าโควตา"}
        </button>
      )}
    </section>
  );
}
