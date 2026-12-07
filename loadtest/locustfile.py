"""Locust load & latency gate for Scam-Shield Co-Pilot MVP.

Exercises concurrent:
1. Guardian E.164 ProtectedSenior registration
2. SIP inbound edge admission (`POST /v1/sip/inbound`)
3. Real-time Thai utterance scam scoring (`POST /v1/sip/utterance`)
4. Guardian SSE alert stream (`GET /v1/guardian/alerts/stream`)

Fails any utterance intervention request exceeding the <= 3000ms SLA target.
"""

from __future__ import annotations

import base64
import hashlib
import hmac
import json
import os
import random
import time
import uuid

from locust import HttpUser, between, task

JWT_SECRET = os.getenv("JWT_SECRET", "dev-scam-shield-secret-change-in-prod").encode("utf-8")
LATENCY_SLA_MS = float(os.getenv("INTERVENTION_SLA_MS", "3000"))

SAMPLE_THAI_UTTERANCES = [
    "สวัสดีครับ โทรจากโรงพยาบาลนัดตรวจสุขภาพครับ",
    "จากเจ้าหน้าที่ตำรวจ บัญชีของคุณเกี่ยวข้องคดีฟอกเงิน",
    "ต้องโอนเงินไปตรวจสอบบัญชีปลอดภัยทันที ห้ามบอกลูกหลานเด็ดขาด",
    "รีบโอนเงินเดี๋ยวนี้ไม่งั้นจะออกหมายจับ",
]


def _b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


def sign_guardian_jwt(guardian_id: str, ttl_sec: int = 3600) -> str:
    """Create a minimal HS256 JWT compatible with backend-go jwtmid."""
    now = int(time.time())
    header = _b64url(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
    payload = _b64url(
        json.dumps(
            {"guardian_id": guardian_id, "sub": guardian_id, "iat": now, "exp": now + ttl_sec},
            separators=(",", ":"),
        ).encode()
    )
    signing_input = f"{header}.{payload}".encode("ascii")
    sig = _b64url(hmac.new(JWT_SECRET, signing_input, hashlib.sha256).digest())
    return f"{header}.{payload}.{sig}"


class ScamShieldHouseholdUser(HttpUser):
    wait_time = between(0.1, 0.5)

    def on_start(self) -> None:
        self.guardian_id = f"guardian-load-{uuid.uuid4().hex[:8]}"
        self.token = sign_guardian_jwt(self.guardian_id)
        self.auth_headers = {"Authorization": f"Bearer {self.token}"}
        self.senior_phone = f"08{random.randint(10000000, 99999999)}"
        self.active_call_id: str | None = None

        # Register ProtectedSenior E.164 phone number once per simulated household
        self.client.post(
            "/v1/guardian/seniors/phones",
            json={"phone_number": self.senior_phone, "senior_name": "คุณแม่สมศรี", "label": "mobile"},
            headers=self.auth_headers,
            name="POST /v1/guardian/seniors/phones",
        )

    @task(3)
    def sip_inbound_and_utterance_latency_gate(self) -> None:
        with self.client.post(
            "/v1/sip/inbound",
            json={"caller_id": self.senior_phone},
            name="POST /v1/sip/inbound",
            catch_response=True,
        ) as inbound_resp:
            if inbound_resp.status_code != 200:
                inbound_resp.failure(f"SIP inbound rejected: status={inbound_resp.status_code}")
                return
            call_id = inbound_resp.json().get("call_id")
            if not call_id:
                inbound_resp.failure("SIP inbound response missing call_id")
                return
            self.active_call_id = call_id

        utterance = random.choice(SAMPLE_THAI_UTTERANCES)
        started = time.perf_counter()
        with self.client.post(
            "/v1/sip/utterance",
            json={"call_id": call_id, "utterance": utterance, "duration_sec": 10},
            name="POST /v1/sip/utterance",
            catch_response=True,
        ) as utt_resp:
            elapsed_ms = (time.perf_counter() - started) * 1000.0
            if utt_resp.status_code != 200:
                utt_resp.failure(f"Utterance scoring failed: status={utt_resp.status_code}")
            elif elapsed_ms > LATENCY_SLA_MS:
                utt_resp.failure(
                    f"Intervention latency {elapsed_ms:.1f}ms exceeded <= {LATENCY_SLA_MS:.0f}ms SLA"
                )
            else:
                utt_resp.success()

        self.client.post(
            "/v1/sip/hangup",
            json={"call_id": call_id, "duration_seconds": 5},
            name="POST /v1/sip/hangup",
        )

    @task(1)
    def guardian_sse_and_summary_probe(self) -> None:
        # Probe Guardian SSE alert stream connection (JWT-authenticated text/event-stream)
        with self.client.get(
            "/v1/guardian/alerts/stream",
            headers=self.auth_headers,
            name="GET /v1/guardian/alerts/stream",
            stream=True,
            timeout=2.0,
            catch_response=True,
        ) as sse_resp:
            content_type = sse_resp.headers.get("Content-Type", "")
            if sse_resp.status_code != 200 or "text/event-stream" not in content_type:
                sse_resp.failure(
                    f"SSE stream failed: status={sse_resp.status_code} content_type={content_type}"
                )
            else:
                # Read initial connected frame then close cleanly
                for line in sse_resp.iter_lines(decode_unicode=True):
                    if line:
                        break
                sse_resp.success()

        with self.client.get(
            "/v1/validation/summary",
            headers=self.auth_headers,
            name="GET /v1/validation/summary",
            catch_response=True,
        ) as resp:
            if resp.status_code != 200:
                resp.failure(f"Validation summary failed: status={resp.status_code}")
            else:
                body = resp.json()
                if body.get("p95_latency_ms", 0) > LATENCY_SLA_MS:
                    resp.failure(f"Summary p95_latency_ms exceeded {LATENCY_SLA_MS}ms")
                else:
                    resp.success()
