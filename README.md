# MockMATE – Technical Mock Interview Platform

Students register, pick a topic and difficulty, answer **five** questions (typed or spoken), and get a scored report with strengths, weaknesses, missing concepts and what to study next.

```
MockMATE-AI/
├─ backend/    FastAPI + SQLAlchemy (SQLite) + JWT
│  └─ app/ml_engine/   question bank, evaluator, report builder, speech-to-text adapter
└─ frontend/   React 18 + Vite + Axios + React Router
```

## Run it

**Backend** (Python 3.10+)
```bash
cd backend
python -m venv .venv && source .venv/bin/activate      # Windows: .venv\Scripts\activate
pip install -r requirements.txt
cp .env.example .env                                   # then set SECRET_KEY to a long random string
uvicorn app.main:app --reload --port 8000
```
API docs: http://localhost:8000/docs

**Frontend** (Node 18+)
```bash
cd frontend
npm install
npm run dev                                            # http://localhost:5173
```
Vite proxies `/api` to port 8000, so no extra config is needed locally. For a separate deployment set `VITE_API_URL` (including `/api`) and add the site to `CORS_ORIGINS` in `backend/.env`.

**Tests**
```bash
cd backend && pytest
```

## Using the app
Register → Dashboard → **Start New Interview** → choose category + difficulty → answer each question → results page. Past interviews and reports are under **History**; unfinished interviews can be resumed.

## How evaluation works (please read)
`app/ml_engine/evaluator.py` is a **keyword/concept-based evaluator**, not an LLM. Each question in `data/questions.json` lists key concepts (with synonyms). An answer is scored on relevance, keyword coverage, concept correctness, completeness and clarity. It rewards covering the right ideas and explaining them clearly, but it **cannot verify that statements are actually true**. The results page says so. To add an LLM judge, subclass `BaseEvaluator`, register it in `EVALUATORS`, and set `EVALUATOR=<name>`.

Questions come from the bank (5 per interview: the chosen difficulty first, topped up from neighbouring levels, ordered easy → hard). Add questions by editing `questions.json`; `question_service.py` is the seam for a generative source later.

## Audio answers
The browser records with `MediaRecorder`, lets you preview / re-record, and uploads as multipart form data. The server only evaluates audio when a speech-to-text engine exists:
```bash
pip install faster-whisper      # also set STT_PROVIDER=faster-whisper (default) and optionally WHISPER_MODEL
```
Without it, `/api/meta` reports `stt_available: false`, the UI explains audio can't be evaluated and asks for a typed answer, and the audio endpoint returns **501** without storing or scoring anything. Browsers only allow the microphone on `https://` or `localhost`.

## API summary
| Method | Path | Purpose |
|---|---|---|
| POST | `/api/auth/register`, `/api/auth/login` | Create account / get JWT |
| GET | `/api/auth/me` | Current user |
| GET | `/api/meta` | Categories, difficulties, STT availability |
| POST | `/api/interviews` | Start interview (5 questions) |
| GET | `/api/interviews`, `/api/stats` | History, dashboard stats |
| GET | `/api/interviews/{id}` | Progress + current question |
| POST | `/api/interviews/{id}/answer` | Submit text answer |
| POST | `/api/interviews/{id}/answer/audio` | Submit recording (multipart) |
| GET | `/api/interviews/{id}/report` | Full report |

## Security notes
Passwords are bcrypt-hashed; JWTs are signed with `SECRET_KEY` (server-side only, never in the frontend). The token is kept in `localStorage` for simplicity, which is exposed to any XSS bug – move to an httpOnly cookie for production. Interviews are scoped to their owner, answers can't be resubmitted, and uploads are size/type-limited. There is no rate limiting or email verification yet.

