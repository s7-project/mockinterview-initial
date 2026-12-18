"""MockMATE ML engine - a standalone FastAPI service.

This service owns everything "ML": the question bank, answer evaluation,
report building and (optional) speech-to-text. It is intentionally isolated
behind a small HTTP API so the implementation can evolve (LLM judge,
embedding-based matching, a hosted STT API, ...) without the Go backend
changing at all:

    GET  /healthz                 liveness + capability summary
    GET  /v1/meta                 categories, difficulties, STT availability
    POST /v1/questions/select     pick questions for a new interview
    POST /v1/evaluate             score one answer
    POST /v1/report               build the final interview report
    POST /v1/transcribe           speech-to-text for an audio answer (501 when unavailable)

Run locally:  uvicorn app.main:app --port 8000   (from ml_engine/)
"""
from __future__ import annotations

import logging
import tempfile
from contextlib import asynccontextmanager
from pathlib import Path
from typing import Iterator

from fastapi import FastAPI, File, HTTPException, UploadFile, status

from . import schemas
from .config import MAX_AUDIO_BYTES
from .core import question_service, stt
from .core.evaluator import QuestionSpec, get_evaluator
from .core.report import build_report

log = logging.getLogger("ml_engine")
ALLOWED_AUDIO_PREFIXES = ("audio/", "video/webm")


@asynccontextmanager
async def lifespan(app: FastAPI) -> Iterator[None]:
    log.info("ML engine ready (evaluator=%s, stt=%s)", get_evaluator().name, stt.is_available())
    yield


app = FastAPI(title="MockMATE ML Engine", version="1.0.0", lifespan=lifespan)


@app.get("/healthz", tags=["service"])
def healthz() -> dict:
    return {"status": "ok", "evaluator": get_evaluator().name, "stt_available": stt.is_available()}


@app.get("/v1/meta", response_model=schemas.MetaResponse, tags=["interview"])
def meta() -> schemas.MetaResponse:
    return schemas.MetaResponse(
        categories=question_service.categories(),
        difficulties=question_service.DIFFICULTIES,
        questions_per_interview=question_service.NUM_QUESTIONS,
        stt_available=stt.is_available(),
        evaluator=get_evaluator().name,
    )


@app.post("/v1/questions/select", response_model=schemas.QuestionSelectResponse, tags=["interview"])
def select_questions(req: schemas.QuestionSelectRequest) -> schemas.QuestionSelectResponse:
    try:
        picked = question_service.select_questions(req.category.strip(), req.difficulty.strip().lower(), req.n)
    except ValueError:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "Unknown category or difficulty")
    return schemas.QuestionSelectResponse(
        questions=[
            schemas.QuestionOut(order=i + 1, text=q["q"], topic=q["t"], difficulty=q["d"], concepts=q["k"])
            for i, q in enumerate(picked)
        ]
    )


@app.post("/v1/evaluate", response_model=schemas.EvaluateResponse, tags=["interview"])
def evaluate(req: schemas.EvaluateRequest) -> schemas.EvaluateResponse:
    spec = QuestionSpec(text=req.question, concepts=req.concepts, difficulty=req.difficulty, topic=req.topic)
    result = get_evaluator().evaluate(spec, req.answer)
    return schemas.EvaluateResponse(**result.to_dict())


@app.post("/v1/report", response_model=schemas.ReportResponse, tags=["interview"])
def report(req: schemas.ReportRequest) -> schemas.ReportResponse:
    return schemas.ReportResponse(
        **build_report(req.category, req.difficulty, [item.model_dump() for item in req.items], req.evaluator)
    )


@app.post("/v1/transcribe", response_model=schemas.TranscribeResponse, tags=["interview"])
def transcribe(audio: UploadFile = File(...)) -> schemas.TranscribeResponse:
    if not (audio.content_type or "").startswith(ALLOWED_AUDIO_PREFIXES):
        raise HTTPException(status.HTTP_415_UNSUPPORTED_MEDIA_TYPE, "Upload an audio recording")
    if not stt.is_available():  # be honest: nothing is scored without a transcript
        raise HTTPException(
            status.HTTP_501_NOT_IMPLEMENTED,
            "No speech-to-text engine is installed on the ML engine, so audio answers cannot be evaluated.",
        )
    data = audio.file.read(MAX_AUDIO_BYTES + 1)
    if not data:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "The recording is empty")
    if len(data) > MAX_AUDIO_BYTES:
        raise HTTPException(status.HTTP_413_REQUEST_ENTITY_TOO_LARGE, "Recording is too large")

    with tempfile.NamedTemporaryFile(suffix=".webm", delete=True) as tmp:
        Path(tmp.name).write_bytes(data)
        try:
            transcript = stt.transcribe(tmp.name)
        except stt.TranscriptionUnavailable as e:
            raise HTTPException(status.HTTP_501_NOT_IMPLEMENTED, str(e))
        except Exception:
            log.exception("transcription failed")
            raise HTTPException(status.HTTP_502_BAD_GATEWAY, "Could not transcribe the recording")
    if not transcript.strip():
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "No speech was detected in the recording")
    return schemas.TranscribeResponse(transcript=transcript.strip())
