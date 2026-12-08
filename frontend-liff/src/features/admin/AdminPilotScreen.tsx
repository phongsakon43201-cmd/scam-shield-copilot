import { type FormEvent, useCallback, useEffect, useState } from "react";
import { ApiError, getApiBaseUrl, getAuthToken, requestOtp, verifyOtp } from "../../api/client";
import "./AdminPilotScreen.css";

interface ValidationSummary {
  activation_rate: number;
  high_risk_hangup_rate: number;
  p95_latency_ms: number;
  real_paid_wtp_rate: number;
  total_households: number;
  total_screened_calls: number;
}

type ScreenState =
  | { status: "loading" }
  | { status: "unauthenticated" }
  | { status: "denied" }
  | { status: "error" }
  | { status: "ready"; summary: ValidationSummary };

function percent(value: number): string {
  return `${Math.round(value * 100)}%`;
}

function gateLabel(passed: boolean): string {
  return passed ? "ผ่านเป้าหมาย" : "ยังไม่ถึงเป้าหมาย";
}

export function AdminPilotScreen() {
  const [screen, setScreen] = useState<ScreenState>({ status: "loading" });
  const [phone, setPhone] = useState("");
  const [otp, setOtp] = useState("");
  const [otpRequested, setOtpRequested] = useState(false);
  const [devOtp, setDevOtp] = useState("");
  const [busy, setBusy] = useState(false);
  const [formError, setFormError] = useState("");

  const loadSummary = useCallback(async () => {
    setScreen({ status: "loading" });
    try {
      const token = getAuthToken();
      const response = await fetch(`${getApiBaseUrl()}/v1/validation/summary`, {
        method: "GET",
        credentials: "include",
        headers: token ? { Authorization: `Bearer ${token}` } : undefined,
      });
      if (response.status === 401) {
        setScreen({ status: "unauthenticated" });
        return;
      }
      if (response.status === 403) {
        setScreen({ status: "denied" });
        return;
      }
      if (!response.ok) {
        setScreen({ status: "error" });
        return;
      }
      setScreen({ status: "ready", summary: await response.json() as ValidationSummary });
    } catch {
      setScreen({ status: "error" });
    }
  }, []);

  useEffect(() => {
    void loadSummary();
  }, [loadSummary]);

  const handleRequestOtp = async () => {
    setBusy(true);
    setFormError("");
    try {
      const response = await requestOtp({ phone });
      setDevOtp(response.dev_otp ?? "");
      setOtpRequested(true);
    } catch (error) {
      setFormError(error instanceof ApiError && error.status === 400
        ? "กรุณากรอกเบอร์มือถือให้ถูกต้อง"
        : "ส่งรหัสไม่ได้ในตอนนี้ กรุณาลองใหม่อีกครั้ง");
    } finally {
      setBusy(false);
    }
  };

  const handleLogin = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setBusy(true);
    setFormError("");
    try {
      await verifyOtp({ phone, otp });
      await loadSummary();
    } catch (error) {
      setFormError(error instanceof ApiError && error.status === 401
        ? "รหัส OTP ไม่ถูกต้องหรือหมดอายุแล้ว"
        : "เข้าสู่ระบบไม่ได้ กรุณาลองใหม่อีกครั้ง");
    } finally {
      setBusy(false);
    }
  };

  if (screen.status === "loading") {
    return <section className="pilot-admin" aria-live="polite"><p>กำลังโหลดผลทดลอง…</p></section>;
  }

  if (screen.status === "unauthenticated") {
    return (
      <section className="pilot-admin">
        <header className="pilot-admin__intro">
          <p className="pilot-admin__eyebrow">พื้นที่ทีมงาน</p>
          <h1>เข้าสู่ระบบผู้ดูแลโครงการ</h1>
          <p>ยืนยันเบอร์มือถือด้วยรหัสที่ส่งทาง SMS เพื่อดูผลทดลอง</p>
        </header>
        <form className="pilot-admin__login" onSubmit={handleLogin}>
          <label htmlFor="pilot-phone">เบอร์มือถือ</label>
          <input id="pilot-phone" autoComplete="tel" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} required />
          <button type="button" onClick={() => void handleRequestOtp()} disabled={busy || !phone.trim()}>
            {busy ? "กำลังส่ง…" : otpRequested ? "ส่งรหัสอีกครั้ง" : "ส่งรหัส OTP"}
          </button>
          {otpRequested && <>
            {devOtp && <p className="pilot-admin__test-code" role="status">รหัสทดสอบสำหรับเครื่องนี้: <strong>{devOtp}</strong></p>}
            <label htmlFor="pilot-otp">รหัส OTP</label>
            <input id="pilot-otp" autoComplete="one-time-code" inputMode="numeric" value={otp} onChange={(e) => setOtp(e.target.value)} required />
            <button type="submit" disabled={busy || !otp.trim()}>{busy ? "กำลังตรวจสอบ…" : "เข้าสู่ระบบ"}</button>
          </>}
          {formError && <p className="pilot-admin__error" role="alert">{formError}</p>}
        </form>
      </section>
    );
  }

  if (screen.status === "denied") {
    return <section className="pilot-admin pilot-admin__message"><h1>หน้านี้สำหรับทีมโครงการ</h1><p>เบอร์นี้ยังไม่มีสิทธิ์ดูผลทดลอง หากคิดว่าเป็นความผิดพลาด กรุณาติดต่อทีมงาน</p></section>;
  }

  if (screen.status === "error") {
    return <section className="pilot-admin pilot-admin__message"><h1>โหลดผลทดลองไม่สำเร็จ</h1><p>กรุณาตรวจสอบการเชื่อมต่อแล้วลองอีกครั้ง</p><button type="button" onClick={() => void loadSummary()}>ลองอีกครั้ง</button></section>;
  }

  const { summary } = screen;
  const gates = [
    { title: "เริ่มใช้งาน", current: percent(summary.activation_rate), target: "70%", passed: summary.activation_rate >= 0.7, detail: "ครัวเรือนที่เริ่มใช้งานได้สำเร็จ" },
    { title: "วางสายเมื่อพบสายเสี่ยง", current: percent(summary.high_risk_hangup_rate), target: "80%", passed: summary.high_risk_hangup_rate >= 0.8 && summary.p95_latency_ms <= 3000, detail: `แจ้งเตือนใน ${ (summary.p95_latency_ms / 1000).toFixed(1) } วินาที (เป้าหมายไม่เกิน 3 วินาที)` },
    { title: "ยอมจ่ายเงินจริง", current: percent(summary.real_paid_wtp_rate), target: "40%", passed: summary.real_paid_wtp_rate >= 0.4, detail: "ผู้ทดลองที่ชำระเงินจริง" },
  ];
  const passedCount = gates.filter((gate) => gate.passed).length;
  const overall = passedCount === gates.length ? "Go" : passedCount > 0 ? "Pivot" : "Kill";

  return (
    <section className="pilot-admin">
      <header className="pilot-admin__intro">
        <p className="pilot-admin__eyebrow">ผลทดลอง 14 วัน</p>
        <h1>แผงติดตามโครงการนำร่อง</h1>
        <p>ภาพรวมจาก {summary.total_households} ครัวเรือน และสายที่ตรวจสอบ {summary.total_screened_calls} ครั้ง</p>
      </header>
      <section className={`pilot-admin__verdict pilot-admin__verdict--${overall.toLowerCase()}`} aria-label={`ผลประเมิน ${overall}`}>
        <span>ผลประเมินตอนนี้</span><strong>{overall}</strong>
        <p>{passedCount} จาก 3 เป้าหมายผ่านเกณฑ์</p>
      </section>
      <div className="pilot-admin__gates">
        {gates.map((gate) => <article className="pilot-admin__gate" key={gate.title}>
          <div className="pilot-admin__gate-heading"><h2>{gate.title}</h2><span className={gate.passed ? "pilot-admin__status is-passed" : "pilot-admin__status"}>{gateLabel(gate.passed)}</span></div>
          <p className="pilot-admin__value">{gate.current}<span> / เป้าหมาย {gate.target}</span></p>
          <p>{gate.detail}</p>
          <progress value={Number.parseInt(gate.current, 10)} max="100" aria-label={`${gate.title} ${gate.current}`} />
        </article>)}
      </div>
    </section>
  );
}
