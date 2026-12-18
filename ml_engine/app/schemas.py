"""Wire contract for the ML engine HTTP API.

The Go backend is the only intended client of this service, so these models
describe exactly the shapes it expects; ``api/ml-engine.openapi.yaml`` is the
human-readable version of the same contract.
"""
from __future__ import annotations

from pydantic import BaseModel, Field


class MetaResponse(BaseModel):
    categories: list[str]
    difficulties: list[str]
    questions_per_interview: int
    stt_available: bool
    evaluator: str


class QuestionSelectRequest(BaseModel):
    category: str
    difficulty: str
    n: int = Field(default=5, ge=1, le=20)


class QuestionOut(BaseModel):
    order: int
    text: str
    topic: str
    difficulty: str
    concepts: list[str]


class QuestionSelectResponse(BaseModel):
    questions: list[QuestionOut]


class EvaluateRequest(BaseModel):
    question: str
    concepts: list[str]
    difficulty: str = "medium"
    topic: str = ""
    answer: str


class EvaluateResponse(BaseModel):
    score: int
    verdict: str
    breakdown: dict[str, int]
    matched_concepts: list[str]
    missing_concepts: list[str]
    feedback: str
    evaluator: str


class ReportItem(BaseModel):
    topic: str
    score: int
    breakdown: dict[str, int]
    missing_concepts: list[str]
    verdict: str


class ReportRequest(BaseModel):
    category: str
    difficulty: str
    evaluator: str = "keyword"
    items: list[ReportItem]


class ReportResponse(BaseModel):
    overall_score: int
    classification: str
    dimension_averages: dict[str, int]
    strengths: list[str]
    weaknesses: list[str]
    missing_concepts: list[dict[str, str]]
    suggestions: list[str]
    recommended_topics: list[str]
    personalised_feedback: str
    evaluator: str


class TranscribeResponse(BaseModel):
    transcript: str
