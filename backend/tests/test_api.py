"""End-to-end API tests. Run with:  pytest   (needs requirements.txt installed)."""
import os
import tempfile

_tmp = tempfile.mkdtemp()
os.environ["DATABASE_URL"] = f"sqlite:///{_tmp}/test.db"
os.environ["SECRET_KEY"] = "test-secret"
os.environ["UPLOAD_DIR"] = f"{_tmp}/uploads"

import pytest  # noqa: E402
from fastapi.testclient import TestClient  # noqa: E402

from app.main import app  # noqa: E402

GOOD = ("It is mutable so you can modify and change it, while the other is immutable and cannot be changed; "
        "square brackets versus parentheses, hashable, faster and uses less memory, as a dictionary key.")


@pytest.fixture(scope="module")
def client():
    with TestClient(app) as c:
        yield c


def register(client, email="a@b.com", name="Asha Rao"):
    r = client.post("/api/auth/register", json={"full_name": name, "email": email, "password": "secret123"})
    assert r.status_code == 201, r.text
    return {"Authorization": f"Bearer {r.json()['access_token']}"}


def test_auth_flow_and_validation(client):
    h = register(client)
    assert client.get("/api/auth/me", headers=h).json()["full_name"] == "Asha Rao"
    assert client.post("/api/auth/register", json={"full_name": "X Y", "email": "a@b.com", "password": "secret123"}).status_code == 409
    assert client.post("/api/auth/register", json={"full_name": "X Y", "email": "bad", "password": "secret123"}).status_code == 422
    assert client.post("/api/auth/register", json={"full_name": "X Y", "email": "c@d.com", "password": "short"}).status_code == 422
    assert client.post("/api/auth/login", json={"email": "a@b.com", "password": "wrong"}).status_code == 401
    assert client.post("/api/auth/login", json={"email": "A@B.com", "password": "secret123"}).status_code == 200
    assert client.get("/api/auth/me").status_code == 401
    assert client.get("/api/interviews").status_code == 401


def test_full_interview_text_flow(client):
    h = register(client, "flow@x.com")
    meta = client.get("/api/meta").json()
    assert "Python" in meta["categories"] and meta["questions_per_interview"] == 5
    assert client.post("/api/interviews", json={"category": "Rust", "difficulty": "easy"}, headers=h).status_code == 422

    st = client.post("/api/interviews", json={"category": "Python", "difficulty": "easy"}, headers=h).json()
    iid = st["id"]
    assert st["total_questions"] == 5 and st["answered"] == 0 and "concepts" not in str(st)
    for n in range(5):
        cur = client.get(f"/api/interviews/{iid}", headers=h).json()["current_question"]
        assert cur["order"] == n + 1
        assert client.post(f"/api/interviews/{iid}/answer", json={"question_id": cur["id"], "answer_text": "   "}, headers=h).status_code == 422
        r = client.post(f"/api/interviews/{iid}/answer", json={"question_id": cur["id"], "answer_text": GOOD}, headers=h)
        assert r.status_code == 200, r.text
        # duplicate submission is rejected
        assert client.post(f"/api/interviews/{iid}/answer", json={"question_id": cur["id"], "answer_text": GOOD}, headers=h).status_code == 409
    assert r.json()["completed"] is True
    assert client.get(f"/api/interviews/{iid}", headers=h).json()["current_question"] is None

    rep = client.get(f"/api/interviews/{iid}/report", headers=h).json()
    assert len(rep["questions"]) == 5 and 0 <= rep["overall_score"] <= 100
    assert rep["report"]["classification"] in {"Excellent", "Good", "Average", "Needs Improvement"}
    assert all(q["evaluation"]["evaluator"] == "keyword" for q in rep["questions"])

    assert client.get("/api/stats", headers=h).json()["completed"] == 1
    hist = client.get("/api/interviews", headers=h).json()
    assert len(hist) == 1 and hist[0]["category"] == "Python"


def test_interviews_are_private_and_report_needs_completion(client):
    h1, h2 = register(client, "p1@x.com"), register(client, "p2@x.com")
    iid = client.post("/api/interviews", json={"category": "SQL", "difficulty": "hard"}, headers=h1).json()["id"]
    assert client.get(f"/api/interviews/{iid}", headers=h2).status_code == 404
    assert client.get(f"/api/interviews/{iid}/report", headers=h1).status_code == 409
    assert client.get("/api/interviews", headers=h2).json() == []


def test_audio_is_not_faked_without_stt(client):
    from app.ml_engine import stt
    if stt.is_available():
        pytest.skip("STT engine installed")
    h = register(client, "audio@x.com")
    st = client.post("/api/interviews", json={"category": "C", "difficulty": "easy"}, headers=h).json()
    r = client.post(f"/api/interviews/{st['id']}/answer/audio", headers=h, data={"question_id": st["current_question"]["id"]},
                    files={"audio": ("a.webm", b"fake-bytes", "audio/webm")})
    assert r.status_code == 501
    assert client.get(f"/api/interviews/{st['id']}", headers=h).json()["answered"] == 0
