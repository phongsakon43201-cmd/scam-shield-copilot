const DEFAULT_API_BASE_URL = "http://localhost:8080";

let inMemoryAuthToken: string | null = null;

export function getApiBaseUrl(): string {
  const configured = import.meta.env.VITE_API_BASE_URL;
  if (configured && configured.trim().length > 0) {
    return configured.trim().replace(/\/+$/, "");
  }
  return import.meta.env.PROD ? "" : DEFAULT_API_BASE_URL;
}

export function setAuthToken(token: string | null): void {
  inMemoryAuthToken = token && token.trim().length > 0 ? token.trim() : null;
}

export function getAuthToken(): string | null {
  return inMemoryAuthToken;
}

export function clearAuthToken(): void {
  inMemoryAuthToken = null;
}

export type RiskTier = "LOW" | "MEDIUM" | "HIGH" | "CRITICAL";
export type CallStatus = "IDLE" | "ACTIVE" | "GRACE" | "ENDED" | "REJECTED";

export interface Guardian {
  id: string;
  phone_e164: string;
  display_name?: string;
  email?: string;
  line_user_id?: string;
  real_paid_converted?: boolean;
  created_at?: string;
}

export interface OTPRequestPayload {
  phone: string;
}

export interface RequestOTPResult {
  status: string;
  phone_e164: string;
  expires_in_sec: number;
  cooldown_sec: number;
  dev_otp?: string;
}

export interface OTPVerifyPayload {
  phone: string;
  otp: string;
}

export interface VerifyOTPResult {
  token: string;
  guardian: Guardian;
}

export interface CreateVoiceProfileRequest {
  consent_granted: boolean;
  guardian_id?: string;
  sample_audio_base64: string;
  warning_text: string;
}

export interface VoiceProfileResponse {
  id: string;
  guardian_id: string;
  status: string;
  consent_pdpa_26: boolean;
  consent_recorded_at?: string;
  warning_mp3_key?: string;
  created_at?: string;
}

export interface EraseVoiceProfileResponse {
  guardian_id: string;
  status: string;
}

export interface PhoneBindingResponse {
  id: string;
  guardian_id: string;
  phone_e164: string;
  senior_name: string;
  label?: string;
  created_at?: string;
}

export interface ListSeniorPhonesResponse {
  guardian_id: string;
  count: number;
  max_phones: number;
  phones: PhoneBindingResponse[];
}

export interface RegisterSeniorPhoneRequest {
  phone_number: string;
  senior_name: string;
  label?: string;
  guardian_id?: string;
}

export interface GuardianQuotaSummary {
  guardian_id: string;
  month_key: string;
  used_seconds: number;
  limit_seconds: number;
  grace_max_seconds: number;
  used_minutes: number;
  limit_minutes: number;
  percent_used: number;
  in_grace_eligible: boolean;
  plan_tier: string;
}

export interface BillingCheckoutRequest {
  plan?: string;
}

export interface BillingCheckoutResult {
  checkout_url: string;
  session_id: string;
  plan: string;
}

export interface CallFeedbackRequest {
  ended_by_senior_hangup: boolean;
  false_positive: boolean;
}

export interface CallFeedbackResponse {
  call_id: string;
  ended_by_senior_hangup: boolean;
  reported_false_positive: boolean;
}

export type WaitlistContactType = "phone" | "line" | "email";

export interface WaitlistSubmissionRequest {
  contact_type: WaitlistContactType;
  contact_value: string;
  note?: string;
}

export interface AlertStreamEvent {
  event_type?: string;
  call_id: string;
  guardian_id?: string;
  call_status?: CallStatus;
  risk_tier: RiskTier;
  risk_score: number;
  masked_utterance: string;
  matched_signals?: string[];
  inject_audio?: boolean;
  cooldown_remaining_sec?: number;
  duration_seconds?: number;
  quota_used_seconds?: number;
  timestamp?: string;
}

export interface ApiErrorBody {
  code?: string;
  error?: string;
  error_code?: string;
  message?: string;
  retry_after_sec?: number;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;
  readonly retryAfterSec?: number;

  constructor(status: number, message: string, code?: string, retryAfterSec?: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.retryAfterSec = retryAfterSec;
  }
}

async function requestJson<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (!headers.has("Accept")) {
    headers.set("Accept", "application/json");
  }
  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (inMemoryAuthToken && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${inMemoryAuthToken}`);
  }

  const response = await fetch(`${getApiBaseUrl()}${path}`, {
    ...init,
    credentials: "include",
    headers,
  });

  const text = await response.text();
  let parsed: unknown = null;
  if (text.length > 0) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = null;
    }
  }

  if (!response.ok) {
    const errBody = (parsed && typeof parsed === "object" ? parsed : {}) as ApiErrorBody;
    const code = errBody.error_code ?? errBody.code;
    const message = errBody.message ?? errBody.error ?? `Request failed with status ${response.status}`;
    throw new ApiError(response.status, message, code, errBody.retry_after_sec);
  }

  return parsed as T;
}

export function requestOtp(payload: OTPRequestPayload): Promise<RequestOTPResult> {
  return requestJson<RequestOTPResult>("/v1/auth/otp/request", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export async function verifyOtp(payload: OTPVerifyPayload): Promise<VerifyOTPResult> {
  const result = await requestJson<VerifyOTPResult>("/v1/auth/otp/verify", {
    method: "POST",
    body: JSON.stringify(payload),
  });
  if (result?.token) {
    setAuthToken(result.token);
  }
  return result;
}

export function createVoiceProfile(
  payload: CreateVoiceProfileRequest,
): Promise<VoiceProfileResponse> {
  return requestJson<VoiceProfileResponse>("/v1/guardian/voice-profile", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function deleteVoiceProfile(): Promise<EraseVoiceProfileResponse> {
  return requestJson<EraseVoiceProfileResponse>("/v1/guardian/voice-profile", {
    method: "DELETE",
  });
}

export function listSeniorPhones(): Promise<ListSeniorPhonesResponse> {
  return requestJson<ListSeniorPhonesResponse>("/v1/guardian/seniors/phones", {
    method: "GET",
  });
}

export function registerSeniorPhone(
  payload: RegisterSeniorPhoneRequest,
): Promise<PhoneBindingResponse> {
  return requestJson<PhoneBindingResponse>("/v1/guardian/seniors/phones", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function getGuardianQuota(): Promise<GuardianQuotaSummary> {
  return requestJson<GuardianQuotaSummary>("/v1/guardian/quota", {
    method: "GET",
  });
}

export function createBillingCheckout(
  payload: BillingCheckoutRequest = { plan: "plus_60" },
): Promise<BillingCheckoutResult> {
  return requestJson<BillingCheckoutResult>("/v1/billing/checkout", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function submitCallFeedback(
  callId: string,
  payload: CallFeedbackRequest,
): Promise<CallFeedbackResponse> {
  return requestJson<CallFeedbackResponse>(
    `/v1/guardian/calls/${encodeURIComponent(callId)}/feedback`,
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
  );
}

export function submitWaitlist(
  payload: WaitlistSubmissionRequest,
): Promise<{ status?: string; message?: string }> {
  return requestJson<{ status?: string; message?: string }>("/v1/waitlist", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function getAlertsStreamUrl(maxEvents?: number): string {
  const base = `${getApiBaseUrl()}/v1/guardian/alerts/stream`;
  if (typeof maxEvents === "number" && Number.isFinite(maxEvents) && maxEvents > 0) {
    return `${base}?max_events=${Math.floor(maxEvents)}`;
  }
  return base;
}

export const apiClient = {
  getApiBaseUrl,
  setAuthToken,
  getAuthToken,
  clearAuthToken,
  requestOtp,
  verifyOtp,
  createVoiceProfile,
  deleteVoiceProfile,
  listSeniorPhones,
  registerSeniorPhone,
  getGuardianQuota,
  createBillingCheckout,
  submitCallFeedback,
  submitWaitlist,
  getAlertsStreamUrl,
};
