import { type ChangeEvent, useEffect, useRef, useState } from "react";
import {
  ApiError,
  createVoiceProfile,
  deleteVoiceProfile,
  requestOtp,
  verifyOtp,
  type VoiceProfileResponse,
} from "../../api/client";
import "./OnboardingScreen.css";

export interface OnboardingScreenProps {
  onCompleted?: () => void;
  isSetupMode?: boolean;
}

const DEFAULT_WARNING_SCRIPT =
  "คุณพ่อคุณแม่คะ อย่าเพิ่งโอนเงินหรือบอกรหัสใครนะคะ เดี๋ยวหนูโทรกลับไปหาเดี๋ยวนี้ค่ะ";

const CONSENT_LABEL_TEXT =
  "ฉันยินยอมให้ระบบใช้ตัวอย่างเสียง 30 วินาที เพื่อสร้างเสียงเตือนความปลอดภัย (ลบไฟล์เสียงต้นฉบับทันทีหลังสร้างเสร็จ และลบโปรไฟล์เสียงถาวรได้ทุกเมื่อ)";

const DELETION_ASSURANCE_TEXT =
  "ระบบลบไฟล์เสียงต้นฉบับทันทีหลังสร้างเสร็จ ไม่เก็บไฟล์เสียงดิบไว้";

const MAX_RECORDING_SECONDS = 30;

function mapOtpError(
  err: unknown,
  phase: "request" | "verify",
): { message: string; retryAfterSec?: number } {
  if (err instanceof ApiError) {
    const detail = `${err.code ?? ""} ${err.message ?? ""}`.toLowerCase();
    if (err.status === 429) {
      if (phase === "verify" || /attempt|lock|max|exceed/.test(detail)) {
        return {
          message:
            "กรอกรหัสผิดเกินจำนวนครั้งที่กำหนด กรุณารอสักครู่แล้วขอรหัส OTP ใหม่",
          retryAfterSec: err.retryAfterSec,
        };
      }
      return {
        message: "เพิ่งขอรหัสไปแล้ว กรุณารอสักครู่แล้วลองใหม่อีกครั้ง",
        retryAfterSec: err.retryAfterSec ?? 60,
      };
    }
    if (err.status === 401) {
      if (/expir/.test(detail)) {
        return { message: "รหัส OTP หมดอายุแล้ว กรุณากดขอรหัสใหม่" };
      }
      return {
        message: "รหัส OTP ไม่ถูกต้องหรือหมดอายุแล้ว กรุณาตรวจสอบหรือขอรหัสใหม่",
      };
    }
    if (err.status === 400) {
      return {
        message:
          phase === "request"
            ? "กรุณากรอกเบอร์มือถือให้ถูกต้อง"
            : "กรุณากรอกรหัส OTP 6 หลักให้ถูกต้อง",
      };
    }
  }
  return {
    message: "ไม่สามารถเชื่อมต่อระบบได้ชั่วคราว กรุณาลองใหม่อีกครั้ง",
  };
}

function mapVoiceError(err: unknown, action: "create" | "delete"): string {
  if (err instanceof ApiError) {
    if (err.status === 401) {
      return "กรุณายืนยันตัวตนด้วยรหัส OTP ก่อนทำรายการ";
    }
    if (err.status === 400) {
      return "ข้อมูลเสียงหรือคำยินยอมไม่ครบถ้วน กรุณาลองใหม่อีกครั้ง";
    }
    if (err.status === 422 || err.code === "PDPA_26_CONSENT_REQUIRED") {
      return "กรุณาติ๊กยินยอมการใช้เสียงก่อนสร้างเสียงเตือนความปลอดภัย";
    }
    if (err.status === 502 || err.code === "VOICE_SYNTHESIS_FAILED") {
      return "ระบบสร้างเสียงเตือนขัดข้องชั่วคราว กรุณาลองอัดหรืออัปโหลดเสียงใหม่อีกครั้ง";
    }
    if (err.status === 404 && action === "delete") {
      return "ไม่พบโปรไฟล์เสียงที่บันทึกไว้ในระบบ";
    }
  }
  return action === "create"
    ? "ไม่สามารถสร้างเสียงเตือนได้ชั่วคราว กรุณาลองใหม่อีกครั้ง"
    : "ไม่สามารถลบโปรไฟล์เสียงได้ชั่วคราว กรุณาลองใหม่อีกครั้ง";
}

async function blobToBase64(blob: Blob): Promise<string> {
  if (typeof FileReader !== "undefined") {
    return new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onloadend = () => {
        const result = typeof reader.result === "string" ? reader.result : "";
        const commaIndex = result.indexOf(",");
        resolve(commaIndex >= 0 ? result.slice(commaIndex + 1) : result);
      };
      reader.onerror = () => reject(new Error("audio_read_failed"));
      reader.readAsDataURL(blob);
    });
  }
  const buffer = await blob.arrayBuffer();
  const bytes = new Uint8Array(buffer);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 1) {
    binary += String.fromCharCode(bytes[i]);
  }
  return btoa(binary);
}

export function OnboardingScreen({
  onCompleted,
  isSetupMode = false,
}: OnboardingScreenProps) {
  // Step 1a: OTP authentication state
  const [phone, setPhone] = useState("");
  const [otpCode, setOtpCode] = useState("");
  const [cooldownSec, setCooldownSec] = useState(0);
  const [isRequestingOtp, setIsRequestingOtp] = useState(false);
  const [isVerifyingOtp, setIsVerifyingOtp] = useState(false);
  const [otpNotice, setOtpNotice] = useState<string | null>(null);
  const [otpError, setOtpError] = useState<string | null>(null);
  const [isOtpVerified, setIsOtpVerified] = useState(false);

  // Step 1b: Explicit consent & VoiceProfile state
  const [consentGranted, setConsentGranted] = useState(false);
  const [isRecording, setIsRecording] = useState(false);
  const [recordingSec, setRecordingSec] = useState(0);
  const [isSubmittingVoice, setIsSubmittingVoice] = useState(false);
  const [voiceProfile, setVoiceProfile] = useState<VoiceProfileResponse | null>(
    null,
  );
  const [voiceNotice, setVoiceNotice] = useState<string | null>(null);
  const [voiceError, setVoiceError] = useState<string | null>(null);

  // Permanent erase dialog state
  const [showEraseDialog, setShowEraseDialog] = useState(false);
  const [isErasingVoice, setIsErasingVoice] = useState(false);

  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const mediaStreamRef = useRef<MediaStream | null>(null);
  const audioChunksRef = useRef<Blob[]>([]);
  const recordingTimerRef = useRef<number | null>(null);

  // 60-second OTP resend cooldown timer
  useEffect(() => {
    if (cooldownSec <= 0) {
      return undefined;
    }
    const timer = window.setInterval(() => {
      setCooldownSec((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [cooldownSec > 0]);

  // Close permanent erase confirmation dialog on Escape key
  useEffect(() => {
    if (!showEraseDialog) {
      return undefined;
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !isErasingVoice) {
        setShowEraseDialog(false);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [showEraseDialog, isErasingVoice]);

  // Cleanup active media stream & recording timer on unmount
  useEffect(() => {
    return () => {
      if (recordingTimerRef.current !== null) {
        window.clearInterval(recordingTimerRef.current);
      }
      if (mediaRecorderRef.current) {
        mediaRecorderRef.current.onstop = null;
      }
      if (mediaStreamRef.current) {
        mediaStreamRef.current.getTracks().forEach((track) => track.stop());
      }
    };
  }, []);

  const stopRecordingTimer = () => {
    if (recordingTimerRef.current !== null) {
      window.clearInterval(recordingTimerRef.current);
      recordingTimerRef.current = null;
    }
  };

  const stopMediaTracks = () => {
    if (mediaStreamRef.current) {
      mediaStreamRef.current.getTracks().forEach((track) => track.stop());
      mediaStreamRef.current = null;
    }
  };

  const handleRequestOtp = async () => {
    const trimmedPhone = phone.trim();
    if (!trimmedPhone) {
      setOtpError("กรุณากรอกเบอร์มือถือของคุณก่อนขอรหัส OTP");
      return;
    }
    setOtpError(null);
    setOtpNotice(null);
    setIsRequestingOtp(true);
    try {
      const result = await requestOtp({ phone: trimmedPhone });
      const nextCooldown =
        typeof result.cooldown_sec === "number" && result.cooldown_sec > 0
          ? result.cooldown_sec
          : 60;
      setCooldownSec(nextCooldown);
      setOtpNotice(
        "ส่งรหัส OTP ทาง SMS แล้ว กรุณากรอกรหัส 6 หลักที่ได้รับเพื่อยืนยันตัวตน",
      );
    } catch (err) {
      const mapped = mapOtpError(err, "request");
      setOtpError(mapped.message);
      if (mapped.retryAfterSec && mapped.retryAfterSec > 0) {
        setCooldownSec(mapped.retryAfterSec);
      }
    } finally {
      setIsRequestingOtp(false);
    }
  };

  const handleVerifyOtp = async () => {
    const trimmedPhone = phone.trim();
    const trimmedOtp = otpCode.trim();
    if (!trimmedPhone || !trimmedOtp) {
      setOtpError("กรุณากรอกเบอร์มือถือและรหัส OTP 6 หลักให้ครบถ้วน");
      return;
    }
    setOtpError(null);
    setIsVerifyingOtp(true);
    try {
      await verifyOtp({ phone: trimmedPhone, otp: trimmedOtp });
      setIsOtpVerified(true);
      setOtpNotice("ยืนยันตัวตนสำเร็จแล้ว");
    } catch (err) {
      const mapped = mapOtpError(err, "verify");
      setOtpError(mapped.message);
    } finally {
      setIsVerifyingOtp(false);
    }
  };

  const submitVoiceSample = async (blob: Blob) => {
    if (!consentGranted) {
      setVoiceError("กรุณาติ๊กยินยอมก่อนสร้างเสียงเตือนความปลอดภัย");
      return;
    }
    setVoiceError(null);
    setVoiceNotice(null);
    setIsSubmittingVoice(true);
    try {
      const base64Audio = await blobToBase64(blob);
      const profile = await createVoiceProfile({
        consent_granted: true,
        sample_audio_base64: base64Audio,
        warning_text: DEFAULT_WARNING_SCRIPT,
      });
      setVoiceProfile(profile);
      setVoiceNotice(
        `สร้างเสียงเตือนสำเร็จแล้ว — ${DELETION_ASSURANCE_TEXT}`,
      );
      if (isSetupMode) {
        onCompleted?.();
      }
    } catch (err) {
      setVoiceError(mapVoiceError(err, "create"));
    } finally {
      setIsSubmittingVoice(false);
    }
  };

  const handleStartRecording = async () => {
    if (!consentGranted || isSubmittingVoice) {
      return;
    }
    setVoiceError(null);
    setVoiceNotice(null);

    if (
      typeof navigator === "undefined" ||
      !navigator.mediaDevices?.getUserMedia ||
      typeof MediaRecorder === "undefined"
    ) {
      setVoiceError(
        "อุปกรณ์นี้ไม่รองรับการอัดเสียงผ่านเบราว์เซอร์ กรุณาใช้ปุ่มอัปโหลดไฟล์เสียงด้านล่างแทน",
      );
      return;
    }

    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      mediaStreamRef.current = stream;
      audioChunksRef.current = [];

      const recorder = new MediaRecorder(stream);
      mediaRecorderRef.current = recorder;

      recorder.ondataavailable = (event: BlobEvent) => {
        if (event.data && event.data.size > 0) {
          audioChunksRef.current.push(event.data);
        }
      };

      recorder.onstop = () => {
        stopRecordingTimer();
        stopMediaTracks();
        setIsRecording(false);
        const audioBlob = new Blob(audioChunksRef.current, {
          type: "audio/webm",
        });
        audioChunksRef.current = [];
        void submitVoiceSample(audioBlob);
      };

      recorder.start();
      setIsRecording(true);
      setRecordingSec(0);

      recordingTimerRef.current = window.setInterval(() => {
        setRecordingSec((prev) => {
          const next = prev + 1;
          if (next >= MAX_RECORDING_SECONDS) {
            if (
              mediaRecorderRef.current &&
              mediaRecorderRef.current.state !== "inactive"
            ) {
              mediaRecorderRef.current.stop();
            }
          }
          return next;
        });
      }, 1000);
    } catch {
      stopRecordingTimer();
      stopMediaTracks();
      setIsRecording(false);
      setVoiceError(
        "ไม่สามารถเปิดไมโครโฟนได้ กรุณาอนุญาตการใช้ไมโครโฟน หรืออัปโหลดไฟล์เสียงแทน",
      );
    }
  };

  const handleStopRecording = () => {
    if (
      mediaRecorderRef.current &&
      mediaRecorderRef.current.state !== "inactive"
    ) {
      mediaRecorderRef.current.stop();
    }
  };

  const handleAudioFileChange = async (
    event: ChangeEvent<HTMLInputElement>,
  ) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) {
      return;
    }
    await submitVoiceSample(file);
  };

  const handleConfirmErase = async () => {
    setIsErasingVoice(true);
    setVoiceError(null);
    setVoiceNotice(null);
    try {
      await deleteVoiceProfile();
      setVoiceProfile(null);
      setShowEraseDialog(false);
      setVoiceNotice("ลบโปรไฟล์เสียงถาวรเรียบร้อยแล้ว");
    } catch (err) {
      setShowEraseDialog(false);
      setVoiceError(mapVoiceError(err, "delete"));
    } finally {
      setIsErasingVoice(false);
    }
  };

  return (
    <div className="onboarding-stack">
      {/* Card 1: Step 1a — OTP Request & Verify + Explicit Consent */}
      <section aria-label="ยืนยันตัวตนและสร้างเสียงเตือน" className="card">
        <h2>
          {isSetupMode
            ? "ขั้นตอนที่ 1: ยืนยันตัวตนและสร้างเสียงเตือนของคุณ"
            : "จัดการเสียงเตือนของคุณ"}
        </h2>
        <p>
          เสียงของคุณจะช่วยเตือนคุณพ่อคุณแม่ทันทีหากมีสายหลอกลวงระหว่างคุย
        </p>

        <div className="onboarding-field">
          <label htmlFor="guardian-phone" className="field-label">
            เบอร์มือถือของคุณ (รับรหัส OTP)
          </label>
          <input
            id="guardian-phone"
            type="tel"
            inputMode="tel"
            autoComplete="tel"
            className="input"
            placeholder="เช่น 081-234-5678"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
          />
        </div>

        <button
          type="button"
          className="btn btn-outline"
          disabled={isRequestingOtp || cooldownSec > 0}
          onClick={() => void handleRequestOtp()}
        >
          {isRequestingOtp
            ? "กำลังส่งรหัส OTP..."
            : cooldownSec > 0
              ? `ขอรหัสใหม่ได้ใน ${cooldownSec} วินาที`
              : "ขอรหัส OTP ทาง SMS"}
        </button>

        <div className="onboarding-field">
          <label htmlFor="guardian-otp" className="field-label">
            รหัส OTP 6 หลัก
          </label>
          <input
            id="guardian-otp"
            type="text"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            className="input"
            placeholder="กรอกรหัส 6 หลัก"
            value={otpCode}
            onChange={(e) => setOtpCode(e.target.value)}
          />
        </div>

        <button
          type="button"
          className="btn btn-primary"
          disabled={isVerifyingOtp || isOtpVerified}
          onClick={() => void handleVerifyOtp()}
        >
          {isVerifyingOtp
            ? "กำลังตรวจสอบรหัส..."
            : isOtpVerified
              ? "ยืนยันตัวตนแล้ว"
              : "ยืนยันรหัส OTP"}
        </button>

        {otpNotice && (
          <p
            role="status"
            className={
              isOtpVerified
                ? "onboarding-notice success"
                : "onboarding-notice info"
            }
          >
            {otpNotice}
          </p>
        )}

        {otpError && (
          <p role="alert" className="onboarding-notice error">
            {otpError}
          </p>
        )}

        <label className="checkbox-row">
          <input
            type="checkbox"
            checked={consentGranted}
            onChange={(e) => setConsentGranted(e.target.checked)}
          />
          <span>{CONSENT_LABEL_TEXT}</span>
        </label>
      </section>

      {/* Card 2: Step 1b — 30-Second Voice Sample & Permanent Erase */}
      <section aria-label="อัดเสียงเตือนความปลอดภัย" className="card">
        <h2>อัดเสียงอ่านข้อความนี้ (30 วินาที)</h2>
        <blockquote className="onboarding-script-box">
          &ldquo;{DEFAULT_WARNING_SCRIPT}&rdquo;
        </blockquote>

        <p className="onboarding-assurance">{DELETION_ASSURANCE_TEXT}</p>

        {isRecording ? (
          <button
            type="button"
            className="btn btn-danger"
            onClick={handleStopRecording}
          >
            หยุดอัดและสร้างเสียงเตือน ({recordingSec}/{MAX_RECORDING_SECONDS} วินาที)
          </button>
        ) : (
          <button
            type="button"
            className="btn btn-primary"
            disabled={!consentGranted || isSubmittingVoice}
            onClick={() => void handleStartRecording()}
          >
            {isSubmittingVoice
              ? "กำลังสร้างเสียงเตือน..."
              : "เริ่มอัดเสียง 30 วินาที"}
          </button>
        )}

        <div className="onboarding-file-wrap">
          <label htmlFor="voice-file-upload" className="field-label">
            อัปโหลดไฟล์เสียงแทนการอัดเสียง
          </label>
          <input
            id="voice-file-upload"
            type="file"
            accept="audio/*"
            className="onboarding-file-input"
            disabled={!consentGranted || isSubmittingVoice || isRecording}
            onChange={(e) => void handleAudioFileChange(e)}
          />
        </div>

        {voiceNotice && (
          <p role="status" className="onboarding-notice success">
            {voiceNotice}
          </p>
        )}

        {voiceError && (
          <p role="alert" className="onboarding-notice error">
            {voiceError}
          </p>
        )}

        <button
          type="button"
          className="btn btn-ghost-danger"
          disabled={isErasingVoice || isSubmittingVoice || isRecording}
          onClick={() => setShowEraseDialog(true)}
        >
          ลบโปรไฟล์เสียงถาวร
        </button>

        {onCompleted && (
          <button
            type="button"
            className={voiceProfile ? "btn btn-primary" : "btn btn-outline"}
            onClick={onCompleted}
          >
            {isSetupMode
              ? "ถัดไป: ตั้งค่าเบอร์ผู้สูงอายุ"
              : "บันทึกและกลับหน้าโควตา"}
          </button>
        )}
      </section>

      {/* Explicit Confirmation Dialog for Permanent Voice Profile Erasure */}
      {showEraseDialog && (
        <div className="onboarding-dialog-backdrop">
          <div
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="erase-voice-dialog-title"
            aria-describedby="erase-voice-dialog-desc"
            className="onboarding-dialog"
          >
            <h3 id="erase-voice-dialog-title">ยืนยันการลบโปรไฟล์เสียงถาวร</h3>
            <p id="erase-voice-dialog-desc">
              หากยืนยัน ระบบจะลบเสียงเตือนของคุณออกถาวรทันที
              และคุณสามารถอัดเสียงใหม่ได้ทุกเมื่อ
            </p>
            <div className="onboarding-dialog-actions">
              <button
                type="button"
                className="btn btn-danger"
                disabled={isErasingVoice}
                onClick={() => void handleConfirmErase()}
              >
                {isErasingVoice ? "กำลังลบโปรไฟล์เสียง..." : "ยืนยันลบถาวร"}
              </button>
              <button
                type="button"
                className="btn btn-outline"
                disabled={isErasingVoice}
                onClick={() => setShowEraseDialog(false)}
              >
                ยกเลิก
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
