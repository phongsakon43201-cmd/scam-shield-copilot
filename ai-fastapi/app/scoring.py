from dataclasses import dataclass
import re
from typing import Literal, Sequence


RiskLevel = Literal["LOW", "MEDIUM", "HIGH", "CRITICAL"]


@dataclass(frozen=True)
class ScoringRule:
    tag: str
    points: int
    pattern: re.Pattern[str]


RULES: tuple[ScoringRule, ...] = (
    ScoringRule(
        tag="CRITICAL_SCAM_PATTERN",
        points=45,
        pattern=re.compile(
            r"บัญชีม้า|โอน.*ตรวจ|ปปง\.|หมายจับ|ห้ามบอกใคร|อย่าบอกลูก|อย่าบอกใคร|"
            r"ฟอกเงิน|โอนเงินเข้าบัญชีตรวจสอบ|บัญชีปลอดภัย",
            re.IGNORECASE,
        ),
    ),
    ScoringRule(
        tag="HIGH_RISK_ACTION",
        points=35,
        pattern=re.compile(
            r"แอดไลน์|วิดีโอคอล|รหัส\s*otp|บอก\s*otp|ขอ\s*otp|กดลิงก์|โอนค่าปรับ|"
            r"บัญชีตรวจสอบ|โหลดแอป|ติดตั้งแอป|รีโมท|แชร์หน้าจอ|โอนเงินด่วน|โอนทันที|โอนเดี๋ยวนี้",
            re.IGNORECASE,
        ),
    ),
    ScoringRule(
        tag="CONTEXT_TRIGGER",
        points=18,
        pattern=re.compile(
            r"เจ้าหน้าที่|ตรวจสอบบัญชี|พัสดุตกค้าง|บัตรเครดิต|ยอดค้าง|บัญชีถูกอายัด|"
            r"กรมสอบสวน|ดีเอสไอ|ศาลอาญา|สถานีตำรวจ|สภ\.",
            re.IGNORECASE,
        ),
    ),
    ScoringRule(
        tag="LEGIT_SIGNAL",
        points=-20,
        pattern=re.compile(
            r"นัดตรวจ|โรงพยาบาล|งดน้ำงดอาหาร|รับยา|คลินิก|ผลตรวจสุขภาพ|นัดพบแพทย์|ยืนยันวันนัด|ใบนัด|"
            r"วันราชการ|เวลาราชการ|เวลาทำการ|ติดต่อ.*ด้วยตนเอง|มารับ.*ด้วยตนเอง|มาที่\s*สภ\.|หนังสือเชิญ|"
            r"ไม่มีค่าใช้จ่าย|สาขาใกล้บ้าน|ติดต่อที่สาขา|ที่สาขา|แอปธนาคารทางการ|ชำระผ่านแอปธนาคาร|"
            r"แจ้งเตือนยอดชำระตามรอบบิล|แจ้งเตือนรอบบิล|ไม่ขอรหัส|ไม่ให้โอนเงิน|ไม่ต้องโอน|"
            r"ไม่ต้องทำรายการใดๆ|เพื่อแจ้งให้ทราบเท่านั้น|แจ้งสิทธิพิเศษ|สอบถามความพึงพอใจ|ประชาสัมพันธ์",
            re.IGNORECASE,
        ),
    ),
)


@dataclass(frozen=True)
class ScoreResult:
    score: int
    delta: int
    risk_level: RiskLevel
    matched_signals: list[str]


def classify_risk_level(score: int) -> RiskLevel:
    if score >= 75:
        return "CRITICAL"
    if score >= 50:
        return "HIGH"
    if score >= 25:
        return "MEDIUM"
    return "LOW"


def score_utterance(
    utterance: str,
    current_score: int = 0,
    existing_signals: Sequence[str] = (),
) -> ScoreResult:
    text = utterance.strip()
    delta = 0
    signals: list[str] = list(dict.fromkeys(existing_signals))

    if text:
        for rule in RULES:
            if rule.pattern.search(text):
                delta += rule.points
                if rule.tag not in signals:
                    signals.append(rule.tag)

    clamped_score = max(0, min(100, current_score + delta))
    return ScoreResult(
        score=clamped_score,
        delta=delta,
        risk_level=classify_risk_level(clamped_score),
        matched_signals=signals,
    )
