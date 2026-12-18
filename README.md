# MockMATE – Technical Mock Interview Platform

Students register, pick a topic and difficulty, answer **five** questions (typed or spoken), and get a scored report with strengths, weaknesses, missing concepts and what to study next.

## Architecture

Three services, one repository:

```
                        ┌────────────────────────┐
 browser ──────────────►│  frontend (React/Vite)  │  :5173
                        └───────────┬────────────┘
                                    │ /api/v1 (JSON, JWT)
                        ┌───────────▼────────────┐        ┌──────────────────────┐
                        │  backend (Go 1.27)     │  HTTP  │  ml_engine (FastAPI) │
                        │  auth · storage ·      │───────►│  question bank ·     │
                        │  interview lifecycle   │ :8000  │  evaluation · STT   │
                        └───────────┬────────────┘        └──────────────────────┘
                                    │ database/sql
                        ┌───────────▼────────────┐
                        │  SQLite (default) or    │
                        │  PostgreSQL (DSN switch)│
                        └────────────────────────┘
```

- **backend/** – Go API server: JWT auth, persistence, the interview state
  machine, audio upload handling. Stdlib-first: `net/http` routing,
  `database/sql`, embedded migrations; third-party only where stdlib has no
  good answer (bcrypt, JWT, SQL drivers, testify).
- **ml_engine/** – standalone Python/FastAPI service owning everything ML:
  question bank, evaluator, report builder, optional speech-to-text. Evolve
  it (LLM judge, hosted STT) without touching the Go code.
- **frontend/** – React 18 + Vite + Axios. Calls only `/api/v1/*`.
- **api/** – the OpenAPI contracts: [`openapi.yaml`](api/openapi.yaml) (public
  API) and [`ml-engine.openapi.yaml`](api/ml-engine.openapi.yaml) (internal).
- Deeper notes: [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

## Quickstart (Docker, one command)

```bash
cp .env.example .env          # then set JWT_SECRET (generator in the file)
make up                       # builds and starts everything
```

App: http://localhost:5173 · API: http://localhost:8080/healthz · Engine: http://localhost:8000/docs

PostgreSQL instead of SQLite:

```bash
make up-postgres              # also needs POSTGRES_PASSWORD in .env
```

Migrations apply automatically at startup in both cases.

## Run without Docker (three terminals)

```bash
# 1. ML engine          (Python 3.10+)
cd ml_engine && python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt && cp .env.example .env
uvicorn app.main:app --reload --port 8000

# 2. Backend            (Go 1.27+)
cd backend && cp .env.example .env        # set JWT_SECRET
go run ./cmd/api                          # :8080

# 3. Frontend           (Node 18+)
cd frontend && npm install
npm run dev                               # :5173, proxies /api -> :8080
```

Or use `make ml`, `make backend`, `make web`.

## Tests

```bash
make test        # Go (testify) + ML engine (pytest) + frontend build
make test-backend
make test-ml
```

CI runs both suites on every push (`.github/workflows/tests.yml`).

## API summary

The full, versioned contract lives in [`api/openapi.yaml`](api/openapi.yaml). Highlights:

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | Liveness + dependency report |
| POST | `/api/v1/auth/register`, `/api/v1/auth/login` | Create account / get JWT |
| GET | `/api/v1/auth/me` | Current user |
| GET | `/api/v1/meta` | Categories, difficulties, STT availability |
| POST | `/api/v1/interviews` | Start interview (5 questions) |
| GET | `/api/v1/interviews`, `/api/v1/stats` | History, dashboard stats |
| GET | `/api/v1/interviews/{id}` | Progress + current question |
| POST | `/api/v1/interviews/{id}/answers` | Submit typed answer (current question) |
| POST | `/api/v1/interviews/{id}/answers/audio` | Submit recording (multipart) |
| GET | `/api/v1/interviews/{id}/report` | Full report |

Every error uses one envelope: `{"error": {"code": "...", "message": "...", "details": [...]}}`.

## Using the app

Register → Dashboard → **Start New Interview** → choose category + difficulty → answer each question → results page. Past interviews and reports are under **History**; unfinished interviews can be resumed.

## How evaluation works (please read)

The engine's `KeywordEvaluator` is honest about being a **concept-coverage
heuristic**, not an LLM: each question in `ml_engine/app/data/questions.json`
lists key concepts (with synonyms); answers are scored on relevance, keyword
coverage, correctness, completeness and clarity. It cannot verify that
statements are true. The results page says so. To plug in an LLM judge,
subclass `BaseEvaluator` in `ml_engine/app/core/evaluator.py`, register it in
`EVALUATORS`, and set `EVALUATOR=<name>`.

Questions come from the bank (5 per interview: chosen difficulty first, topped
up from neighbouring levels, ordered easy → hard).

## Audio answers

The browser records with `MediaRecorder` and uploads as multipart form data.
The ML engine transcribes it and the transcript is evaluated like typed text;
the recording is stored server-side under a generated name. Without a
speech-to-text engine installed, `/api/v1/meta` reports `stt_available:
false`, the UI explains it and asks for a typed answer, and the audio endpoint
returns **501** without storing or scoring anything:

```bash
cd ml_engine && pip install faster-whisper    # audio answers start working
```

## Database

SQLite by default (zero-config dev). Switching to PostgreSQL is a deployment
change, not a code change: `DATABASE_URL=postgres://user:pass@host:5432/mockmate`
(or `make up-postgres` in Docker). Schema migrations are plain SQL files
embedded in the binary and applied at startup, per dialect.

## Security notes

Passwords are bcrypt-hashed; JWTs are HS256-signed with `JWT_SECRET`
(server-side only). The token is kept in `localStorage` for simplicity, which
is exposed to any XSS bug – move to an httpOnly cookie for production.
Interviews are scoped to their owner (someone else's interview is a 404),
answers can't be resubmitted, uploads are size/type-limited and stored under
generated names. There is no rate limiting or email verification yet.

## Migrating from v0 (breaking changes)

This architecture replaces the FastAPI monolith (v0). If you have clients or
scripts against the old API:

- Base path is now `/api/v1` (was `/api`).
- `POST /api/v1/interviews/{id}/answers` no longer takes `question_id`; the
  server applies the answer to the current question and enforces order.
- `POST /api/v1/interviews/{id}/answers/audio` takes only the `audio` part.
- Errors use the `{"error": {...}}` envelope instead of FastAPI's `detail`.
- JWT claim shape is unchanged - with the same `JWT_SECRET`, tokens issued by
  the old backend remain valid.
- SQLite database files from v0 are **not** migrated automatically (the
  v1 schema is fresh); start clean or write a one-off import.

## Roadmap

- [ ] PostgreSQL in production (`make up-postgres` already works; needs real-world soak)
- [ ] LLM-judge evaluator behind the same `/v1/evaluate` contract
- [ ] Question generation instead of the static bank
- [ ] httpOnly cookie sessions, rate limiting, email verification
