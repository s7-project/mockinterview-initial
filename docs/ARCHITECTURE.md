# MockMATE Architecture

This document explains the shape of the system, the reasoning behind it, and
the recipes for changing it safely. The API contracts live in
[`api/openapi.yaml`](../api/openapi.yaml) (public) and
[`api/ml-engine.openapi.yaml`](../api/ml-engine.openapi.yaml) (internal).

## Why three services?

The original product was a single FastAPI process: HTTP, business rules,
persistence and the ML layer all in one deployment unit. That couples two very
different change rates - the API surface (stable, operational) and the ML
layer (experimental, rapidly evolving) - to one runtime, one scaling profile
and one language.

The split:

| Concern | Service | Runtime | Changes when… |
|---|---|---|---|
| Auth, persistence, interview state machine, uploads | `backend/` | Go 1.27, single static binary | product rules change |
| Question bank, evaluation, reporting, STT | `ml_engine/` | Python 3.12 + FastAPI | ML approach changes |
| UI | `frontend/` | React 18 + Vite (static) | UX changes |

The seam between backend and ML engine is a small HTTP contract (6 endpoints).
The Go side is a **typed client** (`internal/mlengine`); the Python side is a
typed FastAPI app with pydantic schemas - both generated from / checked
against the same OpenAPI spec. Swapping the keyword evaluator for an LLM judge
(or the static bank for a generator) never touches Go code.

## Request lifecycle (submitting an answer)

```
POST /api/v1/interviews/42/answers
  │
  ▼ httpapi: recoverer → requestLogger → cors → requireUser (JWT → user)
  ▼ handler: decode + MaxBytesReader + DTO validation
  ▼ service.SubmitText
  │    ├─ repository.GetForUser / Questions      (ownership → 404)
  │    ├─ currentQuestion rules                 (in-progress, in-order → 409)
  │    ├─ mlengine.Evaluate                     (HTTP → ML engine)
  │    ├─ last question? → mlengine.BuildReport (overall score, classification)
  │    └─ repository.SaveAnswer                 (question + interview, one tx)
  ▼ handler: 200 {"completed": true, "state": {...}}
```

Layer responsibilities:

- **httpapi** - routing, middleware, DTO validation, wire names, error
  mapping. Handlers stay thin (decode → validate → service → encode).
- **service** - business rules and error *kinds* (`validation_error`,
  `conflict`, `not_found`, `ml_engine_error`, ...). No SQL, no HTTP types.
- **repository** - the only place that knows SQL. One sentinel error
  (`ErrNotFound`); ownership checks happen in the WHERE clause.
- **domain** - pure structs, no tags; the layers above/below map into their
  own representations.

Dependency direction is enforced by convention (and enforced by `go vet`'s
import-cycle checks): `httpapi → service → repository/domain`, and
`service → mlengine`. Nothing below httpapi imports net/http; nothing but
httpapi knows wire names. That is what makes each layer testable in
isolation and lets the public API evolve without schema churn.

## Error model

Services return `*service.Error{Kind, Message}`; httpapi maps Kind → HTTP
status + stable code. Anything else is a bug and becomes a 500 with a generic
message (the stack goes to logs, not clients). The wire shape is one envelope:

```json
{"error": {"code": "conflict", "message": "This interview is already completed",
           "details": [{"field": "email", "message": "..."}]}}
```

ML engine failures are surfaced as `502 ml_engine_error` with an
operator-facing log line that distinguishes *unreachable* from *responded
badly*. The audio 501 (STT unavailable) is passed through with an honest
message instead of pretending audio was scored.

## Persistence

Plain `database/sql` - no ORM - with two registered drivers:
`modernc.org/sqlite` (pure Go, no CGO) and `jackc/pgx/v5/stdlib`. The URL
scheme picks one: `sqlite://...` or `postgres://...`.

- **Migrations** are plain SQL files embedded via `embed.FS`
  (`internal/database/migrations/{sqlite,postgres}/`), applied at startup in
  filename order, tracked in `schema_migrations`. Adding a migration = one
  file in each dialect folder; `git pull && make backend` is the upgrade
  procedure.
- **Portability**: timestamps are stored as UTC RFC 3339 TEXT and JSON as
  TEXT so both dialects run the *same queries*. `RETURNING id` is used for
  inserts (supported by SQLite 3.35+ and PostgreSQL). The tradeoff (no native
  TIMESTAMPTZ/JSONB yet) is deliberate: the day Postgres becomes the primary
  database, migrating those columns is a small, isolated migration.
- SQLite runs with WAL + busy_timeout + foreign_keys via DSN pragmas and a
  single pooled connection, which removes "database is locked" entirely.

## Auth

bcrypt (via `golang.org/x/crypto`) + HS256 JWTs (`golang-jwt/jwt/v5`). The
claim shape matches the previous Python backend (`sub` user id + `exp`), so
existing sessions survive the migration if `JWT_SECRET` is kept.

## Testing

- **backend**: `httptest` + testify against the real router with a real SQLite
  file and a stub ML engine - exercises auth, the full interview flow,
  privacy, audio paths, outage behaviour (engine down → 502) and CORS.
- **ml_engine**: pytest for the core logic (ported from v0) plus TestClient
  HTTP contract tests.
- CI (`.github/workflows/tests.yml`) runs both suites.

## Recipes

**Add a public endpoint**
1. Add request/response schemas to `api/openapi.yaml` and the DTO in
   `internal/httpapi/dto.go`.
2. Add the business rule (if any) to `internal/service` with its own error
   kind.
3. Register the route in `internal/httpapi/router.go`, write a thin handler,
   add a test with the stub engine.

**Swap the evaluator for an LLM judge**
1. Implement a `BaseEvaluator` subclass in `ml_engine/app/core/evaluator.py`.
2. Register it in `EVALUATORS`, set `EVALUATOR=<name>`.
3. Nothing else changes - the report builder, the Go backend and the
   frontend are already evaluator-agnostic.

**Move to PostgreSQL**
1. `DATABASE_URL=postgres://user:pass@host:5432/mockmate` (or
   `make up-postgres`).
2. Restart. Migrations for the postgres dialect apply automatically.

## Known limitations / roadmap

- No pagination on list endpoints (fine at current scale).
- No rate limiting or email verification.
- localStorage tokens (XSS-exposed) - httpOnly cookies planned.
- Report JSON is stored/passed through as text; typed Postgres JSONB columns
  are a future optimisation.
