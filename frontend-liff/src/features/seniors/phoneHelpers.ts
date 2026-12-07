import { ApiError, type PhoneBindingResponse } from "../../api/client";

export const DEFAULT_MAX_SENIOR_PHONES = 2;

function isValidThaiNationalDigits(national: string): boolean {
  if (national.length === 9) {
    return national[0] === "6" || national[0] === "8" || national[0] === "9";
  }
  if (national.length === 8) {
    return (
      national[0] === "2" ||
      national[0] === "3" ||
      national[0] === "4" ||
      national[0] === "5" ||
      national[0] === "7"
    );
  }
  return false;
}

export function isValidThaiPhoneInput(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed) {
    return false;
  }

  let cleaned = "";
  for (let i = 0; i < trimmed.length; i += 1) {
    const ch = trimmed[i];
    if (ch === "+" && i === 0) {
      cleaned += ch;
    } else if (ch >= "0" && ch <= "9") {
      cleaned += ch;
    } else if (ch === "-" || ch === " " || ch === "(" || ch === ")" || ch === ".") {
      continue;
    } else {
      return false;
    }
  }

  if (!cleaned || cleaned === "+") {
    return false;
  }

  if (cleaned.startsWith("+66")) {
    return isValidThaiNationalDigits(cleaned.slice(3));
  }
  if (cleaned.startsWith("66")) {
    return isValidThaiNationalDigits(cleaned.slice(2));
  }
  if (cleaned.startsWith("0")) {
    return isValidThaiNationalDigits(cleaned.slice(1));
  }

  return false;
}

export function formatThaiPhoneDisplay(phone: string): string {
  const trimmed = phone.trim();
  let national: string | null = null;

  if (trimmed.startsWith("+66")) {
    national = trimmed.slice(3);
  } else if (trimmed.startsWith("0")) {
    national = trimmed.slice(1);
  }

  if (national && /^\d+$/.test(national)) {
    const local = `0${national}`;
    if (local.length === 10) {
      return `${local.slice(0, 3)}-${local.slice(3, 6)}-${local.slice(6)}`;
    }
    if (local.length === 9 && local.startsWith("02")) {
      return `${local.slice(0, 2)}-${local.slice(2, 5)}-${local.slice(5)}`;
    }
    if (local.length === 9) {
      return `${local.slice(0, 3)}-${local.slice(3, 6)}-${local.slice(6)}`;
    }
  }

  return trimmed;
}

export function mapSeniorPhoneError(err: unknown): string {
  if (err instanceof ApiError) {
    const code = (err.code ?? "").toUpperCase();
    if (code === "HOUSEHOLD_PHONE_LIMIT_REACHED") {
      return "ครบจำนวนสูงสุด 2 เบอร์ต่อครอบครัวแล้ว";
    }
    if (code === "PHONE_ALREADY_BOUND" || err.status === 409) {
      return "เบอร์นี้ถูกลงทะเบียนไว้กับครอบครัวอื่นแล้ว กรุณาตรวจสอบหมายเลขอีกครั้ง";
    }
    if (code === "INVALID_PHONE_NUMBER" || code === "INVALID_REQUEST" || err.status === 400) {
      return "รูปแบบเบอร์โทรศัพท์ไม่ถูกต้อง กรุณาตรวจสอบและลองใหม่อีกครั้ง เช่น 089-888-1122";
    }
    if (code === "UNAUTHORIZED" || err.status === 401) {
      return "กรุณายืนยันตัวตนด้วยรหัส OTP ก่อนบันทึกเบอร์ผู้สูงอายุ";
    }
    if (code === "FORBIDDEN_HOUSEHOLD" || err.status === 403) {
      return "ไม่สามารถดำเนินการกับหมายเลขของครอบครัวอื่นได้";
    }
  }
  return "ไม่สามารถบันทึกเบอร์ได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง";
}

export function buildSpeedDialGuideText(phones: PhoneBindingResponse[]): string {
  const names = phones
    .map((p) => p.senior_name.trim())
    .filter((name) => name.length > 0);
  const greeting =
    names.length > 0
      ? `คู่มือตั้งปุ่มโทรด่วนเลข 1 สำหรับ${names.join(" และ ")}`
      : "คู่มือตั้งปุ่มโทรด่วนเลข 1 (ผู้ช่วยกันมิจฉาชีพ)";

  return [
    greeting,
    "1. เปิดแอปโทรศัพท์ แล้วกดค้างที่เลข 1",
    "2. เลือกเบอร์ “ผู้ช่วยกันมิจฉาชีพ”",
    "3. เวลามีสายแปลกโทรมา กด “เพิ่มสาย” แล้วกดเลข 1 ค้างไว้ เพื่อให้ระบบช่วยฟังและเตือนภัยทันที",
  ].join("\n");
}
