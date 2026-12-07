import type { RiskTier } from "../../api/client";

export const VOICE_INJECTION_COOLDOWN_SEC = 30;

export interface NormalizedAlertEvent {
  callId: string;
  riskTier: RiskTier;
  maskedText: string;
  audioInjected: boolean;
  cooldownRemainingSec: number | null;
  timestamp?: string;
}

const VALID_RISK_TIERS: ReadonlySet<string> = new Set<RiskTier>([
  "LOW",
  "MEDIUM",
  "HIGH",
  "CRITICAL",
]);

function pickFirstString(...candidates: unknown[]): string {
  for (const value of candidates) {
    if (typeof value === "string" && value.trim().length > 0) {
      return value.trim();
    }
  }
  return "";
}

export function isHighRiskTier(tier: RiskTier): boolean {
  return tier === "HIGH" || tier === "CRITICAL";
}

export function parseAlertStreamPayload(raw: string): NormalizedAlertEvent | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }

  if (!parsed || typeof parsed !== "object") {
    return null;
  }

  const record = parsed as Record<string, unknown>;
  const rawTier = typeof record.risk_tier === "string" ? record.risk_tier.trim().toUpperCase() : "";
  if (!VALID_RISK_TIERS.has(rawTier)) {
    return null;
  }

  const riskTier = rawTier as RiskTier;
  const callId = pickFirstString(record.call_id);
  const maskedText = pickFirstString(
    record.masked_utterance,
    record.masked_transcript,
    record.transcript_snippet,
  );
  const audioInjected = Boolean(record.inject_audio ?? record.audio_injected);

  let cooldownRemainingSec: number | null = null;
  if (
    typeof record.cooldown_remaining_sec === "number" &&
    Number.isFinite(record.cooldown_remaining_sec)
  ) {
    cooldownRemainingSec = Math.max(0, Math.ceil(record.cooldown_remaining_sec));
  }
  if (
    isHighRiskTier(riskTier) &&
    ((audioInjected && (cooldownRemainingSec === null || cooldownRemainingSec === 0)) ||
      cooldownRemainingSec === null)
  ) {
    cooldownRemainingSec = VOICE_INJECTION_COOLDOWN_SEC;
  }

  const timestamp =
    typeof record.timestamp === "string" && record.timestamp.trim().length > 0
      ? record.timestamp.trim()
      : undefined;

  return {
    callId,
    riskTier,
    maskedText,
    audioInjected,
    cooldownRemainingSec,
    timestamp,
  };
}

export function formatAlertTime(timestamp?: string): string {
  if (!timestamp) {
    return "เมื่อสักครู่";
  }
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) {
    return "เมื่อสักครู่";
  }
  const hours = String(date.getHours()).padStart(2, "0");
  const minutes = String(date.getMinutes()).padStart(2, "0");
  return `${hours}:${minutes}`;
}
