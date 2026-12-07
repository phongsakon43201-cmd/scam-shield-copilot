import { type FormEvent, useEffect, useState } from "react";
import {
  listSeniorPhones,
  registerSeniorPhone,
  type PhoneBindingResponse,
} from "../../api/client";
import {
  buildSpeedDialGuideText,
  DEFAULT_MAX_SENIOR_PHONES,
  formatThaiPhoneDisplay,
  isValidThaiPhoneInput,
  mapSeniorPhoneError,
} from "./phoneHelpers";

export interface SeniorsScreenProps {
  onCompleted?: () => void;
  isSetupMode?: boolean;
}

export function SeniorsScreen({
  onCompleted,
  isSetupMode = false,
}: SeniorsScreenProps) {
  const [phones, setPhones] = useState<PhoneBindingResponse[]>([]);
  const [maxPhones, setMaxPhones] = useState<number>(DEFAULT_MAX_SENIOR_PHONES);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [seniorName, setSeniorName] = useState<string>("");
  const [phoneInput, setPhoneInput] = useState<string>("");
  const [isSubmitting, setIsSubmitting] = useState<boolean>(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [copyStatus, setCopyStatus] = useState<string | null>(null);

  useEffect(() => {
    let active = true;

    async function loadPhones() {
      try {
        const res = await listSeniorPhones();
        if (!active) {
          return;
        }
        setPhones(Array.isArray(res.phones) ? res.phones : []);
        if (typeof res.max_phones === "number" && res.max_phones > 0) {
          setMaxPhones(res.max_phones);
        }
      } catch {
        // Keep UI calm and usable even before OTP auth or when offline
        if (!active) {
          return;
        }
        setPhones([]);
      } finally {
        if (active) {
          setIsLoading(false);
        }
      }
    }

    void loadPhones();
    return () => {
      active = false;
    };
  }, []);

  const isLimitReached = phones.length >= maxPhones;

  const handleRegister = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setErrorMessage(null);
    setSuccessMessage(null);

    if (isLimitReached) {
      setErrorMessage(`ครบจำนวนสูงสุด ${maxPhones} เบอร์ต่อครอบครัวแล้ว`);
      return;
    }

    const trimmedName = seniorName.trim();
    const trimmedPhone = phoneInput.trim();

    if (!trimmedName) {
      setErrorMessage("กรุณาระบุชื่อเรียกผู้สูงอายุ เช่น คุณแม่ หรือ คุณพ่อ");
      return;
    }

    if (!isValidThaiPhoneInput(trimmedPhone)) {
      setErrorMessage("กรุณากรอกเบอร์โทรศัพท์ไทยให้ถูกต้อง เช่น 089-888-1122");
      return;
    }

    setIsSubmitting(true);
    try {
      const created = await registerSeniorPhone({
        senior_name: trimmedName,
        phone_number: trimmedPhone,
      });

      setPhones((prev) => {
        if (prev.some((item) => item.id === created.id)) {
          return prev;
        }
        return [...prev, created];
      });
      setSeniorName("");
      setPhoneInput("");
      setSuccessMessage(`บันทึกเบอร์ของ${created.senior_name || trimmedName}เรียบร้อยแล้ว`);
    } catch (err) {
      setErrorMessage(mapSeniorPhoneError(err));
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleCopyGuide = async () => {
    const guideText = buildSpeedDialGuideText(phones);
    try {
      if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        await navigator.clipboard.writeText(guideText);
        setCopyStatus("คัดลอกคู่มือแล้ว ส่งให้คุณพ่อคุณแม่ทางแชตได้เลย");
        return;
      }
    } catch {
      // Fall through to legacy fallback below
    }

    try {
      const textarea = document.createElement("textarea");
      textarea.value = guideText;
      textarea.setAttribute("readonly", "");
      textarea.style.position = "fixed";
      textarea.style.opacity = "0";
      document.body.appendChild(textarea);
      textarea.select();
      const copied = typeof document.execCommand === "function" && document.execCommand("copy");
      document.body.removeChild(textarea);
      if (copied) {
        setCopyStatus("คัดลอกคู่มือแล้ว ส่งให้คุณพ่อคุณแม่ทางแชตได้เลย");
        return;
      }
    } catch {
      // Ignore fallback error and show calm manual instruction
    }

    setCopyStatus("คัดลอกอัตโนมัติไม่สำเร็จ คุณสามารถแคปหน้าจอคู่มือด้านบนส่งให้ท่านได้ทันที");
  };

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "14px" }}>
      <section aria-label="ตั้งค่าเบอร์ผู้สูงอายุและปุ่มโทรด่วน" className="card">
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: "8px",
            flexWrap: "wrap",
          }}
        >
          <h2>
            {isSetupMode
              ? "ขั้นตอนที่ 2: เบอร์ผู้สูงอายุและปุ่มโทรด่วนเลข 1"
              : "เบอร์ผู้สูงอายุและคู่มือปุ่มโทรด่วน"}
          </h2>
          <span className={isLimitReached ? "status-chip warn" : "status-chip"}>
            ลงทะเบียนแล้ว {phones.length} / {maxPhones} เบอร์
          </span>
        </div>

        <p>
          เพิ่มเบอร์มือถือของคุณพ่อคุณแม่ได้สูงสุด {maxPhones} เบอร์ต่อครอบครัว
          เพื่อให้ระบบจำได้ทันทีเมื่อท่านกดโทรด่วนเข้ามา
        </p>

        {isLoading ? (
          <p role="status">กำลังโหลดรายชื่อเบอร์ผู้สูงอายุ...</p>
        ) : phones.length > 0 ? (
          <ul
            aria-label="รายชื่อเบอร์ผู้สูงอายุที่ลงทะเบียนแล้ว"
            style={{
              listStyle: "none",
              margin: 0,
              padding: 0,
              display: "flex",
              flexDirection: "column",
              gap: "8px",
            }}
          >
            {phones.map((phone) => (
              <li
                key={phone.id}
                style={{
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: "8px",
                  padding: "12px 14px",
                  borderRadius: "var(--radius-md)",
                  backgroundColor: "var(--surface-soft)",
                  border: "1px solid var(--border)",
                }}
              >
                <div style={{ display: "flex", flexDirection: "column", gap: "2px" }}>
                  <strong style={{ color: "var(--ink)", fontSize: "16px" }}>
                    {phone.senior_name || "ผู้สูงอายุ"}
                  </strong>
                  <span style={{ color: "var(--ink-muted)", fontSize: "15px" }}>
                    {formatThaiPhoneDisplay(phone.phone_e164)}
                  </span>
                </div>
                <span className="status-chip">พร้อมดูแล</span>
              </li>
            ))}
          </ul>
        ) : (
          <p>ยังไม่ได้เพิ่มเบอร์ผู้สูงอายุ เริ่มเพิ่มเบอร์แรกด้านล่างได้เลย</p>
        )}

        {isLimitReached && (
          <div className="alert-banner calm" role="status">
            <p>
              ครบจำนวนสูงสุด {maxPhones} เบอร์ต่อครอบครัวแล้ว ระบบพร้อมดูแลทุกหมายเลขที่ลงทะเบียนไว้
            </p>
          </div>
        )}

        {errorMessage && (
          <div
            role="alert"
            style={{
              padding: "12px 14px",
              borderRadius: "var(--radius-md)",
              backgroundColor: "var(--danger-bg)",
              color: "var(--danger)",
              border: "1px solid var(--danger-border)",
              fontWeight: 700,
              fontSize: "15px",
            }}
          >
            {errorMessage}
          </div>
        )}

        {successMessage && (
          <div className="alert-banner calm" role="status">
            <p>{successMessage}</p>
          </div>
        )}

        <form
          onSubmit={handleRegister}
          noValidate
          style={{ display: "flex", flexDirection: "column", gap: "12px" }}
        >
          <div>
            <label htmlFor="senior-name-input" className="field-label">
              ชื่อผู้สูงอายุ
            </label>
            <input
              id="senior-name-input"
              type="text"
              className="input"
              placeholder="เช่น คุณแม่สมศรี"
              value={seniorName}
              onChange={(event) => setSeniorName(event.target.value)}
              disabled={isLimitReached || isSubmitting}
            />
          </div>

          <div>
            <label htmlFor="senior-phone-input" className="field-label">
              เบอร์มือถือผู้สูงอายุ
            </label>
            <input
              id="senior-phone-input"
              type="tel"
              inputMode="tel"
              className="input"
              placeholder="เช่น 089-888-1122"
              value={phoneInput}
              onChange={(event) => setPhoneInput(event.target.value)}
              disabled={isLimitReached || isSubmitting}
            />
          </div>

          <button
            type="submit"
            className="btn btn-primary"
            disabled={isLimitReached || isSubmitting}
          >
            {isSubmitting ? "กำลังบันทึกเบอร์..." : "บันทึกเบอร์ผู้สูงอายุ"}
          </button>
        </form>
      </section>

      <section aria-label="คู่มือสำหรับผู้สูงอายุ: ตั้งปุ่มโทรด่วนเลข 1" className="senior-guide">
        <h3 className="senior-guide-title">คู่มือสำหรับผู้สูงอายุ: ตั้งปุ่มโทรด่วนเลข 1</h3>
        <p className="senior-guide-step">1. เปิดแอปโทรศัพท์ แล้วกดค้างที่เลข 1</p>
        <p className="senior-guide-step">2. เลือกเบอร์ “ผู้ช่วยกันมิจฉาชีพ”</p>
        <p className="senior-guide-step">
          3. เวลามีสายแปลกโทรมา กด “เพิ่มสาย” แล้วกดเลข 1 ค้างไว้
        </p>

        <div
          className="keypad-grid"
          role="img"
          aria-label="แป้นกดโทรศัพท์ แสดงปุ่มเลข 1 กดค้างสำหรับโทรด่วน"
        >
          <div className="keypad-key highlight">
            <span>1</span>
            <small style={{ fontSize: "13px", fontWeight: 700 }}>กดค้าง</small>
          </div>
          <div className="keypad-key">2</div>
          <div className="keypad-key">3</div>
        </div>

        <div style={{ marginTop: "14px", display: "flex", flexDirection: "column", gap: "8px" }}>
          <button type="button" className="btn btn-outline" onClick={handleCopyGuide}>
            คัดลอกคู่มือส่งให้ท่าน
          </button>
          {copyStatus && (
            <p
              role="status"
              style={{
                margin: 0,
                fontSize: "15px",
                fontWeight: 700,
                color: "var(--safe)",
              }}
            >
              {copyStatus}
            </p>
          )}
        </div>
      </section>

      {isSetupMode && onCompleted && (
        <button type="button" className="btn btn-primary" onClick={onCompleted}>
          เริ่มใช้งานหน้าเฝ้าระวัง
        </button>
      )}
    </div>
  );
}
