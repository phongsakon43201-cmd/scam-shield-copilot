import { useEffect, useRef, useState } from "react";
import {
  getAlertsStreamUrl,
  listSeniorPhones,
  submitCallFeedback,
  type RiskTier,
} from "../../api/client";
import {
  formatAlertTime,
  isHighRiskTier,
  parseAlertStreamPayload,
} from "./alertHelpers";

export interface LiveAlertsScreenProps {
  seniorPhone?: string;
  seniorName?: string;
}

type ConnectionState = "connecting" | "connected" | "reconnecting";
type FeedbackState = "idle" | "submitting" | "submitted" | "error";
type FeedbackChoice = "scam" | "false_alarm";

interface TranscriptEntry {
  id: string;
  timeLabel: string;
  text: string;
  riskTier: RiskTier;
}

const MAX_TRANSCRIPT_ITEMS = 50;
const SSE_NAMED_EVENTS = [
  "MEDIUM_RISK_WARNING",
  "HIGH_RISK_CRITICAL",
  "CRITICAL_RISK_ALERT",
  "alert",
  "risk_alert",
] as const;

export function LiveAlertsScreen({
  seniorPhone,
  seniorName,
}: LiveAlertsScreenProps) {
  const [loadedPhone, setLoadedPhone] = useState<string>("");
  const [loadedName, setLoadedName] = useState<string>("");

  useEffect(() => {
    if (seniorPhone && seniorPhone.trim().length > 0) {
      return;
    }

    let active = true;
    void listSeniorPhones()
      .then((res) => {
        if (!active) {
          return;
        }
        const first = res?.phones?.[0];
        if (!first) {
          return;
        }
        if (first.phone_e164) {
          setLoadedPhone(first.phone_e164);
        }
        if (first.senior_name) {
          setLoadedName(first.senior_name);
        }
      })
      .catch(() => {
        // Silently fall back when unauthenticated or network fails
      });

    return () => {
      active = false;
    };
  }, [seniorPhone]);

  const effectiveName = seniorName?.trim() ? seniorName : loadedName;
  const effectivePhone = seniorPhone?.trim() ? seniorPhone : loadedPhone;
  const trimmedName = effectiveName.trim();
  const seniorLabel = trimmedName.length > 0 ? trimmedName : "คุณพ่อคุณแม่";
  const callCtaLabel = trimmedName.length > 0 ? `โทรหา${trimmedName}ทันที` : "โทรหาท่านทันที";
  const normalizedPhone = effectivePhone.trim().replace(/\s+/g, "");
  const telHref = normalizedPhone.length > 0 ? `tel:${normalizedPhone}` : "tel:";

  const [connectionState, setConnectionState] = useState<ConnectionState>(() =>
    typeof EventSource === "undefined" ? "connected" : "connecting",
  );
  const [riskTier, setRiskTier] = useState<RiskTier>("LOW");
  const [cooldownSec, setCooldownSec] = useState<number>(0);
  const [activeCallId, setActiveCallId] = useState<string | null>(null);
  const [transcripts, setTranscripts] = useState<TranscriptEntry[]>([]);
  const [feedbackState, setFeedbackState] = useState<FeedbackState>("idle");
  const [feedbackChoice, setFeedbackChoice] = useState<FeedbackChoice | null>(null);

  const entryCounterRef = useRef(0);
  const activeCallIdRef = useRef<string | null>(null);

  useEffect(() => {
    if (typeof EventSource === "undefined") {
      return;
    }

    const streamUrl = getAlertsStreamUrl();
    const eventSource = new EventSource(streamUrl, { withCredentials: true });

    const handleAlertMessage = (event: Event) => {
      const messageEvent = event as MessageEvent<string>;
      if (typeof messageEvent.data !== "string") {
        return;
      }

      setConnectionState("connected");

      const normalized = parseAlertStreamPayload(messageEvent.data);
      if (!normalized) {
        return;
      }

      setRiskTier(normalized.riskTier);

      if (normalized.callId.length > 0 && normalized.callId !== activeCallIdRef.current) {
        activeCallIdRef.current = normalized.callId;
        setActiveCallId(normalized.callId);
        setFeedbackState("idle");
        setFeedbackChoice(null);
      }

      if (isHighRiskTier(normalized.riskTier)) {
        if (normalized.cooldownRemainingSec !== null) {
          setCooldownSec(normalized.cooldownRemainingSec);
        }
      } else {
        setCooldownSec(0);
      }

      if (normalized.maskedText.length > 0) {
        entryCounterRef.current += 1;
        const nextEntry: TranscriptEntry = {
          id: `${normalized.callId || "call"}-${entryCounterRef.current}`,
          timeLabel: formatAlertTime(normalized.timestamp),
          text: normalized.maskedText,
          riskTier: normalized.riskTier,
        };
        setTranscripts((prev) => [...prev, nextEntry].slice(-MAX_TRANSCRIPT_ITEMS));
      }
    };

    eventSource.onopen = () => {
      setConnectionState("connected");
    };

    eventSource.onerror = () => {
      setConnectionState("reconnecting");
    };

    eventSource.onmessage = handleAlertMessage;

    if (typeof eventSource.addEventListener === "function") {
      for (const eventName of SSE_NAMED_EVENTS) {
        eventSource.addEventListener(eventName, handleAlertMessage);
      }
    }

    return () => {
      if (typeof eventSource.removeEventListener === "function") {
        for (const eventName of SSE_NAMED_EVENTS) {
          eventSource.removeEventListener(eventName, handleAlertMessage);
        }
      }
      eventSource.close();
    };
  }, []);

  useEffect(() => {
    if (cooldownSec <= 0) {
      return;
    }
    const timerId = window.setInterval(() => {
      setCooldownSec((prev) => (prev > 1 ? prev - 1 : 0));
    }, 1000);
    return () => {
      window.clearInterval(timerId);
    };
  }, [cooldownSec > 0]);

  const handleFeedbackSubmit = async (choice: FeedbackChoice) => {
    if (!activeCallId || feedbackState === "submitting") {
      return;
    }

    setFeedbackState("submitting");
    setFeedbackChoice(choice);

    try {
      await submitCallFeedback(activeCallId, {
        ended_by_senior_hangup: choice === "scam",
        false_positive: choice === "false_alarm",
      });
      setFeedbackState("submitted");
    } catch {
      setFeedbackState("error");
    }
  };

  const connectionChipClass =
    connectionState === "connected" ? "status-chip" : "status-chip warn";
  const connectionChipLabel =
    connectionState === "connected"
      ? "เชื่อมต่อเรียลไทม์แล้ว"
      : connectionState === "reconnecting"
        ? "กำลังเชื่อมต่อใหม่..."
        : "กำลังเชื่อมต่อ...";

  return (
    <section
      aria-label="เฝ้าระวังสายสนทนาแบบสด"
      style={{ display: "flex", flexDirection: "column", gap: "14px" }}
    >
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: "8px",
        }}
      >
        <span style={{ fontSize: "14px", fontWeight: 700, color: "var(--ink-muted)" }}>
          สถานะการเฝ้าระวัง
        </span>
        <span className={connectionChipClass} role="status">
          {connectionChipLabel}
        </span>
      </div>

      {isHighRiskTier(riskTier) ? (
        <div className="alert-banner" role="alert">
          <h2>เตือนภัยด่วน: เสี่ยงมิจฉาชีพสูงมาก!</h2>
          <p>
            {cooldownSec > 0
              ? `ระบบเปิดเสียงเตือนของคุณให้ท่านฟังแล้ว (เว้นช่วงเตือนซ้ำอีก ${cooldownSec} วินาที)`
              : "ระบบเปิดเสียงเตือนของคุณให้ท่านฟังแล้ว (พร้อมเตือนซ้ำหากยังมีความเสี่ยง)"}
          </p>
        </div>
      ) : riskTier === "MEDIUM" ? (
        <div className="alert-banner medium" role="status">
          <h2>พบคำพูดน่าสงสัย (ระดับกลาง)</h2>
          <p>แนะนำให้ติดตามข้อความด้านล่าง ยังไม่แทรกเสียงเตือนผู้สูงอายุ</p>
        </div>
      ) : (
        <div className="alert-banner calm" role="status">
          <h2>สายนี้ปกติ ปลอดภัย</h2>
          <p>ระบบกำลังดูแลสายของ{seniorLabel}อยู่เงียบๆ ไม่รบกวนการสนทนา</p>
        </div>
      )}

      <div className="card">
        <h2>ข้อความถอดเสียงล่าสุด (ซ่อนข้อมูลส่วนตัวแล้ว)</h2>
        {transcripts.length === 0 ? (
          <p>ยังไม่มีสายสนทนาที่กำลังเฝ้าระวังในขณะนี้ ข้อมูลส่วนตัวจะถูกซ่อนอัตโนมัติ</p>
        ) : (
          <div
            role="list"
            aria-label="รายการข้อความถอดเสียงล่าสุด"
            style={{ display: "flex", flexDirection: "column", gap: "8px" }}
          >
            {transcripts.map((entry) => (
              <div
                key={entry.id}
                role="listitem"
                className={
                  isHighRiskTier(entry.riskTier) ? "transcript-item high" : "transcript-item"
                }
              >
                {entry.timeLabel} — &ldquo;{entry.text}&rdquo;
              </div>
            ))}
          </div>
        )}
      </div>

      {activeCallId && (
        <div className="card" aria-label="ประเมินความถูกต้องของสายสนทนา">
          <h2>ประเมินความถูกต้องของสายนี้</h2>
          <p>ช่วยยืนยันหลังวางสาย เพื่อให้ระบบปกป้องครอบครัวของคุณแม่นยำยิ่งขึ้น</p>

          {feedbackState === "submitted" ? (
            <p
              role="status"
              style={{ color: "var(--safe)", fontWeight: 700 }}
            >
              บันทึกผลเรียบร้อยแล้ว (
              {feedbackChoice === "scam" ? "มิจฉาชีพจริง" : "สายปกติ ไม่ใช่มิจฉาชีพ"}
              ) ขอบคุณที่ช่วยพัฒนาระบบดูแลครอบครัว
            </p>
          ) : (
            <div style={{ display: "flex", flexDirection: "column", gap: "10px" }}>
              <button
                type="button"
                className="btn btn-ghost-danger"
                disabled={feedbackState === "submitting"}
                onClick={() => {
                  void handleFeedbackSubmit("scam");
                }}
              >
                {feedbackState === "submitting" && feedbackChoice === "scam"
                  ? "กำลังบันทึกผล..."
                  : "มิจฉาชีพจริง"}
              </button>
              <button
                type="button"
                className="btn btn-outline"
                disabled={feedbackState === "submitting"}
                onClick={() => {
                  void handleFeedbackSubmit("false_alarm");
                }}
              >
                {feedbackState === "submitting" && feedbackChoice === "false_alarm"
                  ? "กำลังบันทึกผล..."
                  : "สายปกติ ไม่ใช่มิจฉาชีพ"}
              </button>
              {feedbackState === "error" && (
                <p role="alert" style={{ color: "var(--danger)", fontWeight: 700 }}>
                  ไม่สามารถบันทึกผลได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง
                </p>
              )}
            </div>
          )}
        </div>
      )}

      <div className="sticky-dock">
        <a href={telHref} className="btn btn-danger">
          {callCtaLabel}
        </a>
      </div>
    </section>
  );
}
