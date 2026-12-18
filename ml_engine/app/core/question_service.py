"""Question generation service backed by the JSON question bank.

``select_questions`` is the single entry point. It is deliberately isolated so a
generative (LLM) question source can later replace or extend it without touching the API.
"""
from __future__ import annotations

import json
import random
from functools import lru_cache
from pathlib import Path

DATA_FILE = Path(__file__).resolve().parent.parent / "data" / "questions.json"
DIFFICULTIES = ["easy", "medium", "hard"]
NUM_QUESTIONS = 5
_NEIGHBOURS = {"easy": ["medium", "hard"], "medium": ["easy", "hard"], "hard": ["medium", "easy"]}


@lru_cache(maxsize=1)
def _bank() -> dict:
    with DATA_FILE.open(encoding="utf-8") as f:
        return json.load(f)


def categories() -> list[str]:
    return list(_bank().keys())


def select_questions(category: str, difficulty: str, n: int = NUM_QUESTIONS, rng: random.Random | None = None) -> list[dict]:
    """Pick ``n`` distinct questions: chosen difficulty first, then neighbouring levels, ordered easy -> hard."""
    rng = rng or random
    pool = _bank().get(category)
    if pool is None or difficulty not in DIFFICULTIES:
        raise ValueError("Unknown category or difficulty")
    chosen = rng.sample([q for q in pool if q["d"] == difficulty], k=min(n, sum(q["d"] == difficulty for q in pool)))
    for level in _NEIGHBOURS[difficulty]:
        if len(chosen) >= n:
            break
        extra = [q for q in pool if q["d"] == level and q not in chosen]
        chosen += rng.sample(extra, k=min(n - len(chosen), len(extra)))
    chosen.sort(key=lambda q: DIFFICULTIES.index(q["d"]))
    return chosen[:n]
