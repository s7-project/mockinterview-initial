# MockMATE ML Engine

Standalone ML service for MockMATE. Owns the question bank, answer evaluation,
report building and (optional) speech-to-text. The Go backend is its only client.

Contract: [`../api/ml-engine.openapi.yaml`](../api/ml-engine.openapi.yaml)

## Run locally

```bash
cd ml_engine
python -m venv .venv && source .venv/bin/activate    # Windows: .venv\Scripts\activate
pip install -r requirements.txt
cp .env.example .env
uvicorn app.main:app --reload --port 8000
```

Interactive docs: http://localhost:8000/docs

## Run in Docker

```bash
docker compose up ml_engine        # from the repository root
```

## Tests

```bash
cd ml_engine && pytest
```

## Extending

- **Better evaluation (LLM judge)**: add a `BaseEvaluator` subclass in
  `app/core/evaluator.py`, register it in `EVALUATORS` and set `EVALUATOR=<name>`.
- **Speech-to-text**: `pip install faster-whisper` (already in the image path if
  you add it to `requirements.txt`); audio answers start working with no other
  change - `stt_available` flips to `true` in `/v1/meta`.
- **New capability** (e.g. question generation): add a route here, add the typed
  call in the Go backend's `internal/mlengine` client, and extend both OpenAPI specs.
