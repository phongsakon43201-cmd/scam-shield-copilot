import base64
import binascii
from dataclasses import dataclass
import hashlib
import io
import os

import httpx


# Minimal valid MPEG-1 Layer 3 frame (128 kbps, 44.1 kHz, Mono, ~26.12 ms per frame).
# Header: 0xFF 0xFB 0x90 0xC4 -> 417 bytes per frame.
_MP3_FRAME_HEADER = b"\xff\xfb\x90\xc4"
_MP3_FRAME_SIZE = 417
_MP3_FRAME_DURATION_SEC = 1152 / 44100  # ~0.0261224s
_DEFAULT_WARNING_FRAMES = 172  # ~4.5 seconds of warning audio


@dataclass(frozen=True)
class SynthesisResult:
    voice_profile_id: str
    guardian_id: str
    audio_mp3_base64: str
    duration_sec: float
    content_type: str = "audio/mpeg"


def synthesize_gensub_live(text: str) -> bytes:
    """Call the configured GenSub Live endpoint, or create a deterministic MP3 fallback."""
    url = os.getenv("GENSUB_LIVE_URL", "").strip()
    if url:
        headers = {"Content-Type": "application/json"}
        token = os.getenv("GENSUB_API_TOKEN", "").strip()
        if token:
            headers["Authorization"] = f"Bearer {token}"
        response = httpx.post(url, headers=headers, json={"text": text}, timeout=20.0)
        response.raise_for_status()
        if response.headers.get("content-type", "").startswith("audio/"):
            return response.content
        payload = response.json()
        if payload.get("audio_base64"):
            return base64.b64decode(payload["audio_base64"], validate=True)
        if payload.get("audio_url"):
            audio = httpx.get(payload["audio_url"], timeout=20.0)
            audio.raise_for_status()
            return audio.content
        raise ValueError("GenSub Live response must contain audio_base64, audio_url, or audio bytes")

    digest = hashlib.sha256(text.encode("utf-8")).digest()
    frame_payload = (digest * ((_MP3_FRAME_SIZE // len(digest)) + 1))[:_MP3_FRAME_SIZE - len(_MP3_FRAME_HEADER)]
    return _build_id3v2_header("gensub-fallback") + (_MP3_FRAME_HEADER + frame_payload) * _DEFAULT_WARNING_FRAMES


def _build_id3v2_header(profile_id: str) -> bytes:
    """Build a minimal ID3v2.3 header in memory."""
    tag_text = f"Scam-Shield VoiceProfile {profile_id}".encode("utf-8")
    frame_body = b"\x03" + tag_text  # UTF-8 text encoding marker
    frame = b"TIT2" + len(frame_body).to_bytes(4, "big") + b"\x00\x00" + frame_body

    size = len(frame)
    # Synchsafe 28-bit integer for ID3v2 header size
    synchsafe = bytes(
        [
            (size >> 21) & 0x7F,
            (size >> 14) & 0x7F,
            (size >> 7) & 0x7F,
            size & 0x7F,
        ]
    )
    return b"ID3\x03\x00\x00" + synchsafe + frame


def synthesize_voice_profile(
    guardian_id: str,
    consent_granted: bool,
    sample_base64: str,
) -> SynthesisResult:
    """Synthesize a Guardian's warning .mp3 strictly in memory with zero disk writes."""
    if not consent_granted:
        raise ValueError("Explicit PDPA Section 26 consent is required before voice synthesis.")

    if not sample_base64 or not sample_base64.strip():
        raise ValueError("Transient voice sample payload must not be empty.")

    try:
        raw_bytes = base64.b64decode(sample_base64, validate=True)
    except (binascii.Error, ValueError) as exc:
        raise ValueError("Invalid base64 voice sample payload.") from exc

    if len(raw_bytes) == 0:
        raise ValueError("Decoded voice sample payload is empty.")

    # Process transient sample strictly inside an in-memory buffer and derive deterministic fingerprint.
    sample_buffer = io.BytesIO(raw_bytes)
    try:
        digest = hashlib.sha256(sample_buffer.getvalue()).hexdigest()
    finally:
        sample_buffer.close()
        del raw_bytes

    voice_profile_id = f"vp_{guardian_id}_{digest[:12]}"
    duration_sec = round(_DEFAULT_WARNING_FRAMES * _MP3_FRAME_DURATION_SEC, 2)

    token = os.getenv("BOTNOI_API_TOKEN", "").strip()
    if token:
        base_url = os.getenv("BOTNOI_API_BASE_URL", "https://api-voice.botnoi.ai").rstrip("/")
        warning_text = "แม่ครับ วางสายก่อนนะครับ สายนี้น่าจะเป็นมิจฉาชีพ ห้ามโอนเงินเด็ดขาด"
        try:
            response = httpx.post(
                f"{base_url}/openapi/v1/generate_audio_clone",
                headers={"Botnoi-Token": token, "Content-Type": "application/json"},
                json={"text": warning_text, "speaker_id": guardian_id, "language": "th", "type_media": "mp3", "audio_base64": sample_base64},
                timeout=20.0,
            )
            response.raise_for_status()
            result = response.json()
            audio_url = result.get("audio_url")
            if not audio_url:
                raise ValueError("BOTNOI response did not include audio_url")
            audio_response = httpx.get(audio_url, timeout=20.0)
            audio_response.raise_for_status()
            audio_b64 = base64.b64encode(audio_response.content).decode("ascii")
            return SynthesisResult(
                voice_profile_id=voice_profile_id,
                guardian_id=guardian_id,
                audio_mp3_base64=audio_b64,
                duration_sec=duration_sec,
            )
        except (httpx.HTTPError, ValueError, KeyError) as exc:
            raise RuntimeError(f"BOTNOI voice synthesis failed: {exc}") from exc

    # Construct valid MP3-framed warning audio strictly in memory when BOTNOI is not configured.
    mp3_buffer = io.BytesIO()
    try:
        mp3_buffer.write(_build_id3v2_header(voice_profile_id))
        frame_payload = bytes.fromhex(digest)
        filler_len = _MP3_FRAME_SIZE - len(_MP3_FRAME_HEADER)
        frame_body = (frame_payload * ((filler_len // len(frame_payload)) + 1))[:filler_len]
        single_frame = _MP3_FRAME_HEADER + frame_body
        for _ in range(_DEFAULT_WARNING_FRAMES):
            mp3_buffer.write(single_frame)

        audio_b64 = base64.b64encode(mp3_buffer.getvalue()).decode("ascii")
    finally:
        mp3_buffer.close()

    return SynthesisResult(
        voice_profile_id=voice_profile_id,
        guardian_id=guardian_id,
        audio_mp3_base64=audio_b64,
        duration_sec=duration_sec,
    )
