from fastapi import FastAPI, HTTPException, status
from pydantic import BaseModel, Field

from app.scoring import RiskLevel, score_utterance
from app.synthesis import synthesize_gensub_live, synthesize_voice_profile
import base64


app = FastAPI(
    title="Scam-Shield Co-Pilot AI Service",
    version="0.1.0",
    description="Stateless Thai scam risk scoring and zero-retention VoiceProfile synthesis.",
)


class ScoreUtteranceRequest(BaseModel):
    call_id: str = Field(..., min_length=1)
    utterance: str
    current_score: int = Field(default=0, ge=0, le=100)
    matched_signals: list[str] = Field(default_factory=list)


class ScoreUtteranceResponse(BaseModel):
    score: int = Field(..., ge=0, le=100)
    delta: int
    risk_level: RiskLevel
    matched_signals: list[str]


class SynthesizeVoiceProfileRequest(BaseModel):
    guardian_id: str = Field(..., min_length=1)
    consent_granted: bool
    sample_base64: str


class SynthesizeVoiceProfileResponse(BaseModel):
    voice_profile_id: str
    guardian_id: str
    audio_mp3_base64: str
    duration_sec: float
    content_type: str = "audio/mpeg"


class GenSubLiveRequest(BaseModel):
    text: str = Field(..., min_length=1)


class GenSubLiveResponse(BaseModel):
    audio_base64: str
    content_type: str = "audio/mpeg"


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "ai-fastapi"}


@app.post("/ai/score-utterance", response_model=ScoreUtteranceResponse)
def api_score_utterance(payload: ScoreUtteranceRequest) -> ScoreUtteranceResponse:
    result = score_utterance(
        utterance=payload.utterance,
        current_score=payload.current_score,
        existing_signals=payload.matched_signals,
    )
    return ScoreUtteranceResponse(
        score=result.score,
        delta=result.delta,
        risk_level=result.risk_level,
        matched_signals=result.matched_signals,
    )


@app.post("/ai/voice-profile/synthesize", response_model=SynthesizeVoiceProfileResponse)
def api_synthesize_voice_profile(
    payload: SynthesizeVoiceProfileRequest,
) -> SynthesizeVoiceProfileResponse:
    try:
        result = synthesize_voice_profile(
            guardian_id=payload.guardian_id,
            consent_granted=payload.consent_granted,
            sample_base64=payload.sample_base64,
        )
    except ValueError as exc:
        raise HTTPException(
            status_code=status.HTTP_422_UNPROCESSABLE_CONTENT,
            detail=str(exc),
        ) from exc
    except RuntimeError as exc:
        raise HTTPException(status_code=status.HTTP_502_BAD_GATEWAY, detail=str(exc)) from exc

    return SynthesizeVoiceProfileResponse(
        voice_profile_id=result.voice_profile_id,
        guardian_id=result.guardian_id,
        audio_mp3_base64=result.audio_mp3_base64,
        duration_sec=result.duration_sec,
        content_type=result.content_type,
    )


@app.post("/ai/gensub/live", response_model=GenSubLiveResponse)
def api_gensub_live(payload: GenSubLiveRequest) -> GenSubLiveResponse:
    try:
        audio = synthesize_gensub_live(payload.text)
    except Exception as exc:
        raise HTTPException(status_code=status.HTTP_502_BAD_GATEWAY, detail=f"GenSub Live synthesis failed: {exc}") from exc
    return GenSubLiveResponse(audio_base64=base64.b64encode(audio).decode("ascii"))
