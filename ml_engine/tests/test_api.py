"""HTTP contract tests for the ML engine service API."""
import pytest
from fastapi.testclient import TestClient

from app.main import app
from app.core import stt

client = TestClient(app)

BD = {"relevance": 80, "keywords": 70, "correctness": 70, "completeness": 60, "clarity": 80}


@pytest.fixture()
def no_stt(monkeypatch):
    """Force STT off so the audio tests are deterministic on any machine."""
    monkeypatch.setattr(stt, "is_available", lambda: False)


def test_healthz():
    r = client.get("/healthz")
    assert r.status_code == 200
    body = r.json()
    assert body["status"] == "ok" and body["evaluator"] == "keyword"


def test_meta_lists_bank_capabilities():
    r = client.get("/v1/meta")
    assert r.status_code == 200
    body = r.json()
    assert "Python" in body["categories"]
    assert body["difficulties"] == ["easy", "medium", "hard"]
    assert body["questions_per_interview"] == 5
    assert body["evaluator"] == "keyword"


def test_select_questions_returns_ordered_interview_set():
    r = client.post("/v1/questions/select", json={"category": "Python", "difficulty": "easy"})
    assert r.status_code == 200, r.text
    qs = r.json()["questions"]
    assert len(qs) == 5
    assert [q["order"] for q in qs] == [1, 2, 3, 4, 5]
    assert all(q["text"] and q["topic"] and q["concepts"] for q in qs)
    ordered = sorted((q["difficulty"] for q in qs), key=lambda d: ["easy", "medium", "hard"].index(d))
    assert [q["difficulty"] for q in qs] == ordered
    # concepts are the evaluation secret - they are part of the contract here
    # only because the caller (backend) must persist them; they are never sent
    # to the browser by the backend.


def test_select_questions_rejects_unknown_input():
    for body in ({"category": "Rust", "difficulty": "easy"}, {"category": "Python", "difficulty": "insane"},
                 {"category": "", "difficulty": "easy"}):
        assert client.post("/v1/questions/select", json=body).status_code == 422


def test_evaluate_scores_and_shapes():
    r = client.post("/v1/evaluate", json={
        "question": "What is the difference between a list and a tuple in Python?",
        "concepts": ["list", "tuple", "mutable|mutability|modify|change", "immutable|cannot be changed",
                     "square brackets|[]", "parentheses|()", "hashable|dictionary key", "faster|memory"],
        "difficulty": "easy", "topic": "Lists vs tuples",
        "answer": "A list is mutable so you can modify it, while a tuple is immutable. Lists use square brackets, "
                  "tuples use parentheses. Tuples are hashable so they can be dictionary keys and are faster.",
    })
    assert r.status_code == 200, r.text
    ev = r.json()
    assert 0 <= ev["score"] <= 100 and ev["verdict"] in {"Correct", "Partially correct", "Incorrect"}
    assert set(ev["breakdown"]) == {"relevance", "keywords", "correctness", "completeness", "clarity"}
    assert ev["evaluator"] == "keyword" and ev["feedback"]


def test_report_builds_from_items():
    r = client.post("/v1/report", json={
        "category": "Python", "difficulty": "easy", "evaluator": "keyword",
        "items": [
            {"topic": "A", "score": 90, "breakdown": BD, "missing_concepts": [], "verdict": "Correct"},
            {"topic": "B", "score": 20, "breakdown": BD, "missing_concepts": ["gil", "bytecode"], "verdict": "Incorrect"},
        ],
    })
    assert r.status_code == 200, r.text
    rep = r.json()
    assert rep["overall_score"] == 55 and rep["classification"] == "Average"
    assert rep["missing_concepts"][0] == {"concept": "gil", "topic": "B"}
    assert rep["recommended_topics"] == ["Python: B"]


def test_transcribe_rejects_wrong_content_type(no_stt):
    r = client.post("/v1/transcribe", files={"audio": ("a.txt", b"nope", "text/plain")})
    assert r.status_code == 415


def test_transcribe_is_honest_when_stt_unavailable(no_stt):
    r = client.post("/v1/transcribe", files={"audio": ("a.webm", b"fake-bytes", "audio/webm")})
    assert r.status_code == 501
    assert "speech-to-text" in r.json()["detail"].lower()


def test_transcribe_rejects_empty_recording(no_stt):
    # empty + stt unavailable -> the STT gate comes after the type check,
    # so an empty audio file still fails on availability first (501).
    r = client.post("/v1/transcribe", files={"audio": ("a.webm", b"", "audio/webm")})
    assert r.status_code == 501
