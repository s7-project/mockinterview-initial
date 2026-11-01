from datetime import datetime, timezone
from statistics import mean

from fastapi import APIRouter, Depends, File, Form, HTTPException, UploadFile, status
from sqlalchemy import select
from sqlalchemy.orm import Session

from .. import config
from ..database import get_db
from ..ml_engine import question_service, stt
from ..ml_engine.evaluator import QuestionSpec, get_evaluator
from ..ml_engine.report import build_report
from ..models import Interview, InterviewQuestion, User
from ..schemas import AnswerIn, InterviewCreate
from ..security import get_current_user

router = APIRouter(prefix="/api", tags=["interviews"])
ALLOWED_AUDIO_PREFIXES = ("audio/", "video/webm")


# ---------- helpers ----------
def _get_interview(db: Session, interview_id: int, user: User) -> Interview:
    iv = db.get(Interview, interview_id)
    if iv is None or iv.user_id != user.id:
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Interview not found")
    return iv


def _current(iv: Interview) -> InterviewQuestion | None:
    return next((q for q in iv.questions if q.answered_at is None), None)


def _state(iv: Interview) -> dict:
    cur = _current(iv) if iv.status == "in_progress" else None
    return {
        "id": iv.id, "category": iv.category, "difficulty": iv.difficulty, "status": iv.status,
        "total_questions": len(iv.questions),
        "answered": sum(q.answered_at is not None for q in iv.questions),
        "current_question": {"id": cur.id, "order": cur.order, "text": cur.text} if cur else None,
    }


def _iso(dt: datetime | None) -> str | None:
    """SQLite returns naive datetimes; they are stored as UTC, so tag them before sending."""
    if dt is None:
        return None
    return (dt if dt.tzinfo else dt.replace(tzinfo=timezone.utc)).isoformat()


def _summary(iv: Interview) -> dict:
    return {
        "id": iv.id, "category": iv.category, "difficulty": iv.difficulty, "status": iv.status,
        "overall_score": iv.overall_score, "classification": iv.classification,
        "answered": sum(q.answered_at is not None for q in iv.questions),
        "total_questions": len(iv.questions),
        "created_at": _iso(iv.created_at), "completed_at": _iso(iv.completed_at),
    }


def _submit(db: Session, iv: Interview, q: InterviewQuestion, text: str, mode: str, audio_path: str | None = None) -> dict:
    """Evaluate and persist one answer, finalising the interview after the last question."""
    if iv.status != "in_progress":
        raise HTTPException(status.HTTP_409_CONFLICT, "This interview is already completed")
    cur = _current(iv)
    if q.answered_at is not None:
        raise HTTPException(status.HTTP_409_CONFLICT, "This question has already been answered")
    if cur is None or cur.id != q.id:
        raise HTTPException(status.HTTP_409_CONFLICT, "Questions must be answered in order")

    evaluator = get_evaluator()
    result = evaluator.evaluate(QuestionSpec(q.text, q.concepts, q.difficulty, q.topic), text)
    q.answer_text, q.answer_mode, q.audio_path = text, mode, audio_path
    q.score, q.evaluation = result.score, result.to_dict()
    q.answered_at = datetime.now(timezone.utc)

    completed = all(x.answered_at is not None for x in iv.questions)
    if completed:
        items = [{"topic": x.topic, "score": x.score, "breakdown": x.evaluation["breakdown"],
                  "missing_concepts": x.evaluation["missing_concepts"], "verdict": x.evaluation["verdict"]}
                 for x in iv.questions]
        report = build_report(iv.category, iv.difficulty, items, evaluator.name)
        iv.report, iv.overall_score, iv.classification = report, report["overall_score"], report["classification"]
        iv.status, iv.completed_at = "completed", datetime.now(timezone.utc)
    db.commit()
    return {"completed": completed, "state": _state(iv)}


def _validated_question(iv: Interview, question_id: int) -> InterviewQuestion:
    q = next((x for x in iv.questions if x.id == question_id), None)
    if q is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, "Question not found in this interview")
    return q


# ---------- routes ----------
@router.get("/health")
def health():
    return {"status": "ok"}


@router.get("/meta")
def meta():
    return {"categories": question_service.categories(), "difficulties": question_service.DIFFICULTIES,
            "questions_per_interview": question_service.NUM_QUESTIONS, "stt_available": stt.is_available(),
            "evaluator": get_evaluator().name}


@router.post("/interviews", status_code=status.HTTP_201_CREATED)
def create_interview(body: InterviewCreate, db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    try:
        picked = question_service.select_questions(body.category, body.difficulty)
    except ValueError:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "Unknown category or difficulty")
    iv = Interview(user_id=user.id, category=body.category, difficulty=body.difficulty)
    iv.questions = [InterviewQuestion(order=i + 1, text=p["q"], topic=p["t"], difficulty=p["d"], concepts=p["k"])
                    for i, p in enumerate(picked)]
    db.add(iv)
    db.commit()
    return _state(iv)


@router.get("/interviews")
def list_interviews(db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    rows = db.scalars(select(Interview).where(Interview.user_id == user.id).order_by(Interview.created_at.desc())).all()
    return [_summary(iv) for iv in rows]


@router.get("/stats")
def stats(db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    rows = db.scalars(select(Interview).where(Interview.user_id == user.id)).all()
    scores = [iv.overall_score for iv in rows if iv.status == "completed" and iv.overall_score is not None]
    return {"completed": len(scores), "in_progress": sum(iv.status == "in_progress" for iv in rows),
            "average_score": round(mean(scores)) if scores else None, "best_score": max(scores) if scores else None}


@router.get("/interviews/{interview_id}")
def get_interview(interview_id: int, db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    return _state(_get_interview(db, interview_id, user))


@router.post("/interviews/{interview_id}/answer")
def submit_text_answer(interview_id: int, body: AnswerIn, db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    iv = _get_interview(db, interview_id, user)
    text = body.answer_text.strip()
    if not text:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "Answer cannot be empty")
    return _submit(db, iv, _validated_question(iv, body.question_id), text, "text")


@router.post("/interviews/{interview_id}/answer/audio")
async def submit_audio_answer(interview_id: int, question_id: int = Form(...), audio: UploadFile = File(...),
                              db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    iv = _get_interview(db, interview_id, user)
    q = _validated_question(iv, question_id)
    if q.answered_at is not None:
        raise HTTPException(status.HTTP_409_CONFLICT, "This question has already been answered")
    if not (audio.content_type or "").startswith(ALLOWED_AUDIO_PREFIXES):
        raise HTTPException(status.HTTP_415_UNSUPPORTED_MEDIA_TYPE, "Upload an audio recording")
    if not stt.is_available():  # be honest: nothing is stored or scored without a transcript
        raise HTTPException(status.HTTP_501_NOT_IMPLEMENTED,
                            "Speech-to-text is not enabled on this server, so audio answers cannot be evaluated. Please type your answer instead.")
    data = await audio.read(config.MAX_AUDIO_BYTES + 1)
    if not data:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "The recording is empty")
    if len(data) > config.MAX_AUDIO_BYTES:
        raise HTTPException(status.HTTP_413_REQUEST_ENTITY_TOO_LARGE, "Recording is too large")

    config.UPLOAD_DIR.mkdir(parents=True, exist_ok=True)
    path = config.UPLOAD_DIR / f"interview{iv.id}_q{q.id}.webm"  # server-generated name only
    path.write_bytes(data)
    try:
        transcript = stt.transcribe(str(path))
    except stt.TranscriptionUnavailable as e:
        path.unlink(missing_ok=True)
        raise HTTPException(status.HTTP_501_NOT_IMPLEMENTED, str(e))
    except Exception:
        path.unlink(missing_ok=True)
        raise HTTPException(status.HTTP_502_BAD_GATEWAY, "Could not transcribe the recording. Please try again or type your answer.")
    if not transcript.strip():
        path.unlink(missing_ok=True)
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_ENTITY, "No speech was detected. Please re-record or type your answer.")
    out = _submit(db, iv, q, transcript.strip(), "audio", str(path))
    out["transcript"] = transcript.strip()
    return out


@router.get("/interviews/{interview_id}/report")
def get_report(interview_id: int, db: Session = Depends(get_db), user: User = Depends(get_current_user)):
    iv = _get_interview(db, interview_id, user)
    if iv.status != "completed":
        raise HTTPException(status.HTTP_409_CONFLICT, "Interview is not completed yet")
    return {
        **_summary(iv), "report": iv.report,
        "questions": [{"id": q.id, "order": q.order, "question": q.text, "topic": q.topic, "difficulty": q.difficulty,
                       "answer": q.answer_text, "answer_mode": q.answer_mode, "score": q.score, "evaluation": q.evaluation}
                      for q in iv.questions],
    }
