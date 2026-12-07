export interface QuotaScreenProps {
  onOpenVoiceSettings?: () => void;
}

export function QuotaScreen({ onOpenVoiceSettings }: QuotaScreenProps) {
  return (
    <section aria-label="เสียงเตือนและโควตาการดูแล" className="card">
      <h2>เสียงเตือนและโควตาการดูแลรายเดือน</h2>
      <p>
        แพ็กเกจฟรีดูแลได้ 25 นาทีต่อเดือน พร้อมเวลาคุ้มครองต่อเนื่องเพิ่มอีก 5 นาทีจนจบสาย
      </p>
      {onOpenVoiceSettings && (
        <button
          type="button"
          className="btn btn-outline"
          onClick={onOpenVoiceSettings}
        >
          จัดการเสียงเตือนของคุณ
        </button>
      )}
    </section>
  );
}
