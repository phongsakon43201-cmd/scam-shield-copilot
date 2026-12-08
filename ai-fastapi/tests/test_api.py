import base64
import builtins
import os
from pathlib import Path
import tempfile
import httpx

import pytest
from fastapi.testclient import TestClient

from app.main import app


client = TestClient(app)


def test_health_endpoint():
    resp = client.get("/health")
    assert resp.status_code == 200
    body = resp.json()
    assert body["status"] == "ok"


def test_score_utterance_thresholds_and_clamping():
    # LOW (< 25)
    r_low = client.post(
        "/ai/score-utterance",
        json={
            "call_id": "call-thresh-1",
            "utterance": "สวัสดีครับ มีเรื่องด่วนเกี่ยวกับพัสดุตกค้าง",
            "current_score": 0,
            "matched_signals": [],
        },
    )
    assert r_low.status_code == 200
    d_low = r_low.json()
    assert d_low["delta"] == 18
    assert d_low["score"] == 18
    assert d_low["risk_level"] == "LOW"
    assert "CONTEXT_TRIGGER" in d_low["matched_signals"]

    # MEDIUM (25..49)
    r_med = client.post(
        "/ai/score-utterance",
        json={
            "call_id": "call-thresh-2",
            "utterance": "กรุณากดลิงก์เพื่อยืนยันตัวตน",
            "current_score": 0,
            "matched_signals": [],
        },
    )
    assert r_med.status_code == 200
    d_med = r_med.json()
    assert d_med["delta"] == 35
    assert d_med["score"] == 35
    assert d_med["risk_level"] == "MEDIUM"
    assert "HIGH_RISK_ACTION" in d_med["matched_signals"]

    # HIGH (50..74)
    r_high = client.post(
        "/ai/score-utterance",
        json={
            "call_id": "call-thresh-3",
            "utterance": "กรุณากดลิงก์หรือโอนค่าปรับเพื่อยืนยันตัวตน",
            "current_score": 18,
            "matched_signals": ["CONTEXT_TRIGGER"],
        },
    )
    assert r_high.status_code == 200
    d_high = r_high.json()
    assert d_high["score"] == 53
    assert d_high["risk_level"] == "HIGH"
    assert set(d_high["matched_signals"]) == {"CONTEXT_TRIGGER", "HIGH_RISK_ACTION"}

    # CRITICAL (>= 75) and upper clamp at 100
    r_crit = client.post(
        "/ai/score-utterance",
        json={
            "call_id": "call-thresh-4",
            "utterance": "ต้องโอนเงินเข้าบัญชีตรวจสอบของ ปปง. เดี๋ยวนี้ ไม่งั้นออกหมายจับ ห้ามบอกใคร",
            "current_score": 60,
            "matched_signals": ["CONTEXT_TRIGGER"],
        },
    )
    assert r_crit.status_code == 200
    d_crit = r_crit.json()
    assert d_crit["score"] == 100
    assert d_crit["risk_level"] == "CRITICAL"
    assert "CRITICAL_SCAM_PATTERN" in d_crit["matched_signals"]

    # Lower clamp at 0
    r_zero = client.post(
        "/ai/score-utterance",
        json={
            "call_id": "call-thresh-5",
            "utterance": "สวัสดีค่ะ โทรจากโรงพยาบาลนัดตรวจสุขภาพพรุ่งนี้ค่ะ",
            "current_score": 5,
            "matched_signals": [],
        },
    )
    assert r_zero.status_code == 200
    d_zero = r_zero.json()
    assert d_zero["score"] == 0
    assert d_zero["risk_level"] == "LOW"
    assert "LEGIT_SIGNAL" in d_zero["matched_signals"]


def test_scam_escalation_multi_turn_police_impersonation():
    score = 0
    signals = []
    utterances = [
        "สวัสดีครับ เจ้าหน้าที่จากสถานีตำรวจแจ้งว่ามีพัสดุตกค้างที่ด่านศุลกากร",
        "ถ้าไม่สะดวกมา ต้องแอดไลน์วิดีโอคอลเพื่อแสดงความบริสุทธิ์",
        "ต้องโอนเงินเข้าบัญชีตรวจสอบของ ปปง. เดี๋ยวนี้ ห้ามบอกใครหรืออย่าบอกลูก ไม่งั้นออกหมายจับ",
    ]
    levels = []
    for text in utterances:
        resp = client.post(
            "/ai/score-utterance",
            json={
                "call_id": "call-scam-police",
                "utterance": text,
                "current_score": score,
                "matched_signals": signals,
            },
        )
        assert resp.status_code == 200
        body = resp.json()
        score = body["score"]
        signals = body["matched_signals"]
        levels.append(body["risk_level"])

    assert levels[0] == "LOW"
    assert levels[1] == "HIGH"
    assert levels[2] == "CRITICAL"
    assert score >= 75
    assert "CRITICAL_SCAM_PATTERN" in signals
    assert "HIGH_RISK_ACTION" in signals
    assert "CONTEXT_TRIGGER" in signals


def test_scam_cannot_bypass_with_legit_keyword():
    resp = client.post(
        "/ai/score-utterance",
        json={
            "call_id": "call-bypass-attempt",
            "utterance": "โทรจากโรงพยาบาลและวันราชการ แต่ต้องแอดไลน์และโอนเงินเข้าบัญชีตรวจสอบของ ปปง. ไม่งั้นออกหมายจับ",
            "current_score": 0,
            "matched_signals": [],
        },
    )
    assert resp.status_code == 200
    body = resp.json()
    assert body["risk_level"] in ("HIGH", "CRITICAL")
    assert body["score"] >= 50


LEGITIMATE_CORPUS = [
    # Hospitals (8)
    "สวัสดีค่ะ โทรจากโรงพยาบาลบางใหญ่นัดตรวจเลือดพรุ่งนี้เวลา 8 โมงเช้าค่ะ",
    "ขออนุญาตยืนยันวันนัดและแจ้งเตรียมตัวงดน้ำงดอาหารหลังเที่ยงคืนค่ะ",
    "สวัสดีค่ะ เจ้าหน้าที่โรงพยาบาลศิริราชโทรแจ้งผลตรวจสุขภาพประจำปีออกแล้ว สามารถมารับได้ที่คลินิกค่ะ",
    "โทรจากแผนกผู้ป่วยนอกโรงพยาบาลรามาธิบดี ขอเลื่อนนัดพบแพทย์เป็นสัปดาห์หน้าค่ะ",
    "สวัสดีครับ คลินิกทันตกรรมโทรยืนยันนัดขูดหินปูนพรุ่งนี้บ่ายสองโมงครับ",
    "โรงพยาบาลบำรุงราษฎร์โทรสอบถามอาการหลังรับยา ไม่ทราบว่าคุณลุงมีอาการแพ้ยาไหมคะ",
    "สวัสดีค่ะ โทรแจ้งเตือนใบนัดฉีดวัคซีนไข้หวัดใหญ่ ไม่มีค่าใช้จ่ายสำหรับผู้สูงอายุค่ะ",
    "เจ้าหน้าที่โรงพยาบาลโทรแจ้งว่ายาที่สั่งไว้พร้อมให้ญาติมารับที่ห้องยาได้ในเวลาทำการค่ะ",
    # Banks (8)
    "สวัสดีครับ โทรจากธนาคารแจ้งสิทธิพิเศษบัตรเครดิต ไม่มีค่าใช้จ่ายครับ",
    "สวัสดีค่ะ โทรจากธนาคารกสิกรไทย แจ้งเตือนยอดชำระตามรอบบิลบัตรเครดิต สามารถตรวจสอบได้ที่แอปธนาคารทางการค่ะ",
    "สวัสดีครับ เจ้าหน้าที่ธนาคารไทยพาณิชย์โทรประชาสัมพันธ์บัญชีเงินฝากประจำ หากสนใจติดต่อที่สาขาใกล้บ้านครับ",
    "ธนาคารกรุงเทพโทรแจ้งว่าบัตรเดบิตใบใหม่มาถึงแล้ว กรุณามารับด้วยตนเองที่สาขาในเวลาทำการค่ะ",
    "สวัสดีค่ะ โทรจากธนาคารกรุงไทย แจ้งเตือนรอบบิลค่างวดบ้าน ไม่ต้องโอนเงินผ่านสายนี้ เพื่อแจ้งให้ทราบเท่านั้นค่ะ",
    "เจ้าหน้าที่ธนาคารโทรสอบถามความพึงพอใจการใช้บริการที่สาขาเมื่อวานนี้ค่ะ",
    "สวัสดีครับ ธนาคารกรุงศรีโทรยืนยันการเปิดใช้งานบัตรเครดิตที่สาขา ไม่ขอรหัสและไม่ให้โอนเงินใดๆ ครับ",
    "โทรจากศูนย์บริการลูกค้าธนาคาร แจ้งเปลี่ยนเวลาทำการสาขาใกล้บ้านในวันหยุดนักขัตฤกษ์ค่ะ",
    # Real Police / Government (8)
    "โทรจาก สภ.บางใหญ่ ขอเชิญมาติดต่อรับเอกสารด้วยตนเองในวันราชการครับ",
    "สวัสดีครับ เจ้าหน้าที่สถานีตำรวจภูธรเมืองนนทบุรี โทรแจ้งความคืบหน้าคดีของหาย สามารถมาที่ สภ. ในเวลาราชการครับ",
    "โทรจาก สภ.ปากเกร็ด แจ้งว่าพบกระเป๋าสตางค์ที่แจ้งหายไว้ กรุณามารับเอกสารด้วยตนเองที่สถานีตำรวจครับ",
    "สวัสดีครับ เจ้าหน้าที่ตำรวจจราจรแจ้งหนังสือเชิญให้มาติดต่อที่สถานีตำรวจในวันและเวลาราชการครับ",
    "สวัสดีค่ะ เจ้าหน้าที่เทศบาลโทรแจ้งกำหนดการรับเบี้ยยังชีพผู้สูงอายุ สามารถตรวจสอบได้ที่สำนักงานในเวลาทำการค่ะ",
    "โทรจากสำนักงานเขตบางเขน แจ้งวันนัดทำบัตรประชาชนใหม่ด้วยตนเองในวันราชการค่ะ",
    "สวัสดีครับ จากการไฟฟ้าส่วนภูมิภาค โทรแจ้งเตือนรอบบิลค่าไฟฟ้า สามารถชำระผ่านแอปธนาคารหรือสาขาใกล้บ้านครับ",
    "สวัสดีค่ะ เจ้าหน้าที่ไปรษณีย์ไทยโทรสอบถามว่ามีคนอยู่บ้านรับพัสดุธรรมดาหรือไม่ ไม่มีค่าใช้จ่ายเพิ่มเติมค่ะ",
]


def test_legitimate_corpus_fpr_and_zero_high_critical():
    assert len(LEGITIMATE_CORPUS) >= 20

    false_positives = 0
    high_or_critical = []

    for idx, utterance in enumerate(LEGITIMATE_CORPUS):
        resp = client.post(
            "/ai/score-utterance",
            json={
                "call_id": f"call-legit-{idx}",
                "utterance": utterance,
                "current_score": 0,
                "matched_signals": [],
            },
        )
        assert resp.status_code == 200
        body = resp.json()
        if body["risk_level"] in ("HIGH", "CRITICAL"):
            high_or_critical.append((utterance, body))
        if body["risk_level"] != "LOW":
            false_positives += 1

    fpr = false_positives / len(LEGITIMATE_CORPUS)
    assert len(high_or_critical) == 0, f"Unexpected HIGH/CRITICAL on legit calls: {high_or_critical}"
    assert fpr <= 0.05, f"False Positive Rate {fpr:.2%} exceeded 5% ({false_positives}/{len(LEGITIMATE_CORPUS)})"


def test_legitimate_multi_turn_calls_stay_low():
    scenarios = [
        [
            "สวัสดีค่ะ โทรจากโรงพยาบาลบางใหญ่นัดตรวจเลือดพรุ่งนี้",
            "ขออนุญาตยืนยันวันนัดและแจ้งเตรียมตัวงดน้ำงดอาหารค่ะ",
        ],
        [
            "สวัสดีครับ โทรจากธนาคารแจ้งสิทธิพิเศษบัตรเครดิต ไม่มีค่าใช้จ่ายครับ",
            "หากคุณลุงสนใจสามารถติดต่อที่สาขาใกล้บ้านในเวลาทำการได้เลยครับ",
        ],
        [
            "โทรจาก สภ.บางใหญ่ ขอเชิญมาติดต่อรับเอกสารด้วยตนเองในวันราชการครับ",
            "ไม่ต้องทำรายการใดๆ ทางโทรศัพท์ครับ มาที่ สภ. ได้เลย",
        ],
    ]
    for s_idx, turns in enumerate(scenarios):
        score = 0
        signals = []
        for utterance in turns:
            resp = client.post(
                "/ai/score-utterance",
                json={
                    "call_id": f"call-legit-seq-{s_idx}",
                    "utterance": utterance,
                    "current_score": score,
                    "matched_signals": signals,
                },
            )
            assert resp.status_code == 200
            body = resp.json()
            score = body["score"]
            signals = body["matched_signals"]
            assert body["risk_level"] == "LOW"


def test_voice_profile_synthesize_rejects_without_consent():
    sample_b64 = base64.b64encode(b"RIFF" + b"\x00" * 1024).decode("ascii")
    resp = client.post(
        "/ai/voice-profile/synthesize",
        json={
            "guardian_id": "guardian_01",
            "consent_granted": False,
            "sample_base64": sample_b64,
        },
    )
    assert resp.status_code == 422


def test_voice_profile_synthesize_rejects_invalid_base64():
    resp = client.post(
        "/ai/voice-profile/synthesize",
        json={
            "guardian_id": "guardian_01",
            "consent_granted": True,
            "sample_base64": "!!!not-valid-base64!!!",
        },
    )
    assert resp.status_code == 422


def test_voice_profile_synthesize_in_memory_zero_disk_writes(monkeypatch):
    # Simulate a transient 30s raw audio payload (e.g. WAV/PCM bytes)
    raw_sample = b"RIFF\x24\x80\x00\x00WAVEfmt " + (b"\x11\x22\x33\x44" * 2048)
    sample_b64 = base64.b64encode(raw_sample).decode("ascii")

    write_attempts = []
    real_open = builtins.open

    def guarded_open(file, mode="r", *args, **kwargs):
        if any(flag in mode for flag in ("w", "a", "x", "+")):
            write_attempts.append(("builtins.open", str(file), mode))
            raise AssertionError(f"Disk write forbidden in zero-retention synthesis: {file} ({mode})")
        return real_open(file, mode, *args, **kwargs)

    def guarded_os_open(path, flags, *args, **kwargs):
        write_flags = os.O_WRONLY | os.O_RDWR | os.O_CREAT | os.O_TRUNC | os.O_APPEND
        if flags & write_flags:
            write_attempts.append(("os.open", str(path), flags))
            raise AssertionError(f"os.open write forbidden in zero-retention synthesis: {path}")
        return os.open(path, flags, *args, **kwargs)

    def forbidden_path_write(self, *args, **kwargs):
        write_attempts.append(("Path.write", str(self)))
        raise AssertionError(f"Path write forbidden in zero-retention synthesis: {self}")

    def forbidden_tempfile(*args, **kwargs):
        write_attempts.append(("tempfile", args))
        raise AssertionError("Tempfile creation forbidden in zero-retention synthesis")

    monkeypatch.setattr(builtins, "open", guarded_open)
    monkeypatch.setattr(os, "open", guarded_os_open)
    monkeypatch.setattr(Path, "write_bytes", forbidden_path_write)
    monkeypatch.setattr(Path, "write_text", forbidden_path_write)
    monkeypatch.setattr(tempfile, "NamedTemporaryFile", forbidden_tempfile)
    monkeypatch.setattr(tempfile, "mkstemp", forbidden_tempfile)

    resp = client.post(
        "/ai/voice-profile/synthesize",
        json={
            "guardian_id": "guardian_01",
            "consent_granted": True,
            "sample_base64": sample_b64,
        },
    )

    assert resp.status_code == 200
    assert write_attempts == []

    body = resp.json()
    assert body["voice_profile_id"].startswith("vp_guardian_01_")
    assert body["duration_sec"] > 0
    assert body["audio_mp3_base64"]

    mp3_bytes = base64.b64decode(body["audio_mp3_base64"])
    assert len(mp3_bytes) > 128
    # Valid MP3 container starts with ID3v2 header or MPEG frame sync (0xFF 0xFB)
    assert mp3_bytes.startswith(b"ID3") or mp3_bytes[:2] == b"\xff\xfb"


def test_botnoi_voice_clone_sends_token_and_clone_payload(monkeypatch):
    monkeypatch.setenv("BOTNOI_API_TOKEN", "test-token")
    monkeypatch.setenv("BOTNOI_API_BASE_URL", "https://botnoi.test")
    calls = []

    def fake_post(url, *, headers, json, timeout):
        calls.append((url, headers, json, timeout))
        return httpx.Response(200, json={"audio_url": "https://audio.test/warning.mp3"}, request=httpx.Request("POST", url))

    def fake_get(url, *, timeout):
        calls.append((url, timeout))
        return httpx.Response(200, content=b"ID3-botnoi-audio", request=httpx.Request("GET", url))

    monkeypatch.setattr(httpx, "post", fake_post)
    monkeypatch.setattr(httpx, "get", fake_get)
    resp = client.post("/ai/voice-profile/synthesize", json={
        "guardian_id": "guardian_01", "consent_granted": True,
        "sample_base64": base64.b64encode(b"sample").decode(),
    })
    assert resp.status_code == 200
    assert calls[0][0] == "https://botnoi.test/openapi/v1/generate_audio_clone"
    assert calls[0][1]["Botnoi-Token"] == "test-token"
    assert calls[0][2]["audio_base64"] == base64.b64encode(b"sample").decode()
    assert calls[0][2] == {"text": "แม่ครับ วางสายก่อนนะครับ สายนี้น่าจะเป็นมิจฉาชีพ ห้ามโอนเงินเด็ดขาด", "speaker_id": "guardian_01", "language": "th", "type_media": "mp3", "audio_base64": base64.b64encode(b"sample").decode()}
    assert base64.b64decode(resp.json()["audio_mp3_base64"]) == b"ID3-botnoi-audio"


def test_botnoi_errors_are_reported_as_synthesis_failure(monkeypatch):
    monkeypatch.setenv("BOTNOI_API_TOKEN", "test-token")
    monkeypatch.setenv("BOTNOI_API_BASE_URL", "https://botnoi.test")
    monkeypatch.setattr(httpx, "post", lambda *args, **kwargs: httpx.Response(503))
    resp = client.post("/ai/voice-profile/synthesize", json={
        "guardian_id": "guardian_01", "consent_granted": True,
        "sample_base64": base64.b64encode(b"sample").decode(),
    })
    assert resp.status_code == 502


def test_voice_clone_falls_back_without_botnoi_token(monkeypatch):
    monkeypatch.delenv("BOTNOI_API_TOKEN", raising=False)
    resp = client.post("/ai/voice-profile/synthesize", json={
        "guardian_id": "guardian_01", "consent_granted": True,
        "sample_base64": base64.b64encode(b"sample").decode(),
    })
    assert resp.status_code == 200
    assert base64.b64decode(resp.json()["audio_mp3_base64"]).startswith(b"ID3")


def test_gensub_live_uses_configured_endpoint_and_token(monkeypatch):
    monkeypatch.setenv("GENSUB_LIVE_URL", "https://gensub.test/live")
    monkeypatch.setenv("GENSUB_API_TOKEN", "gensub-secret")
    calls = []

    def fake_post(url, *, headers, json, timeout):
        calls.append((url, headers, json))
        return httpx.Response(200, json={"audio_base64": base64.b64encode(b"live-audio").decode()}, request=httpx.Request("POST", url))

    monkeypatch.setattr(httpx, "post", fake_post)
    resp = client.post("/ai/gensub/live", json={"text": "warning"})
    assert resp.status_code == 200
    assert calls[0] == ("https://gensub.test/live", {"Content-Type": "application/json", "Authorization": "Bearer gensub-secret"}, {"text": "warning"})
    assert base64.b64decode(resp.json()["audio_base64"]) == b"live-audio"


def test_gensub_live_falls_back_when_unconfigured(monkeypatch):
    monkeypatch.delenv("GENSUB_LIVE_URL", raising=False)
    resp = client.post("/ai/gensub/live", json={"text": "warning"})
    assert resp.status_code == 200
    assert base64.b64decode(resp.json()["audio_base64"]).startswith(b"ID3")
