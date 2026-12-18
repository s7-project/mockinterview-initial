# MockMATE Backend (Go)

Typed, compiled API server. Owns authentication, persistence (SQLite by
default, PostgreSQL ready) and the interview lifecycle; delegates all ML work
to the [`ml_engine`](../ml_engine/) service.

Public API spec: [`../api/openapi.yaml`](../api/openapi.yaml)
Architecture: [`../docs/ARCHITECTURE.md`](../docs/ARCHITECTURE.md)

## Run locally

```bash
cd backend
cp .env.example .env        # set JWT_SECRET
go run ./cmd/api            # listens on :8080, migrates automatically
```

Needs the ML engine on `:8000` (see its README, or `make ml`).

## Tests

```bash
go test ./...      # or: make test-backend
```

## Layout

```
backend/
├─ cmd/api/              entrypoint: config, wiring, graceful shutdown
└─ internal/
   ├─ config/            env (+ tiny .env loader)
   ├─ database/          connection by scheme + embedded SQL migrations
   ├─ domain/            entities (no SQL, no JSON tags)
   ├─ repository/        the only place that knows SQL
   ├─ service/           business rules + ML orchestration
   ├─ mlengine/          typed HTTP client for the ML engine
   ├─ auth/              bcrypt + JWT (HS256)
   └─ httpapi/           router (stdlib mux), middleware, DTOs, handlers
```

The one rule that keeps this maintainable: dependencies point downwards only
(httpapi -> service -> repository/domain; service -> mlengine). Nothing below
`httpapi` imports `net/http`, and nothing but `httpapi` knows wire names.

## Configuration

| Variable | Default | Notes |
|---|---|---|
| `HTTP_ADDR` | `:8080` | listen address |
| `DATABASE_URL` | `sqlite://data/mockmate.db` | `postgres://...` to switch |
| `JWT_SECRET` | random (dev) | set it; logins reset otherwise |
| `ACCESS_TOKEN_TTL_MINUTES` | `120` | token lifetime |
| `CORS_ORIGINS` | `http://localhost:5173,...` | comma-separated |
| `ML_ENGINE_URL` | `http://127.0.0.1:8000` | ML service |
| `ML_TIMEOUT_SECONDS` | `120` | per-call timeout (STT is slow) |
| `UPLOAD_DIR` | `uploads` | audio answer storage |
| `MAX_AUDIO_MB` | `10` | upload cap |

## Database

Plain `database/sql` + embedded migrations (`internal/database/migrations/`)
applied at startup. To move to PostgreSQL: set `DATABASE_URL=postgres://...`
and restart - no code changes. New migrations must be added to both dialect
folders with the same filename.
