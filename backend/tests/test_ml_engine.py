import json
import random

from app.ml_engine import question_service as qs
from app.ml_engine.evaluator import KeywordEvaluator, QuestionSpec
from app.ml_engine.report import build_report, classify

EXPECTED_CATEGORIES = ["Python", "Java", "C", "C++", "SQL", "DBMS", "OOP",
                       "Data Structures and Algorithms", "General Technical"]


def spec(q):
    return QuestionSpec(text=q["q"], concepts=q["k"], difficulty=q["d"], topic=q["t"])


def test_all_categories_present_and_questions_well_formed():
    assert qs.categories() == EXPECTED_CATEGORIES
    for cat, pool in json.load(qs.DATA_FILE.open()).items():
        assert len(pool) >= 8, cat
        for q in pool:
            assert q["d"] in qs.DIFFICULTIES and q["q"] and q["t"] and len(q["k"]) >= 5


def test_select_exactly_five_distinct_for_every_combo():
    for cat in qs.categories():
        for diff in qs.DIFFICULTIES:
            picked = qs.select_questions(cat, diff, rng=random.Random(1))
            assert len(picked) == 5
            assert len({q["q"] for q in picked}) == 5
            assert sum(q["d"] == diff for q in picked) >= 2


def test_select_rejects_unknown_input():
    for args in [("Rust", "easy"), ("Python", "insane")]:
        try:
            qs.select_questions(*args)
        except ValueError:
            continue
        raise AssertionError("expected ValueError")


def test_good_answer_beats_weak_and_offtopic():
    q = spec(qs.select_questions("Python", "easy", rng=random.Random(0))[0])
    q = spec(next(x for x in json.load(qs.DATA_FILE.open())["Python"] if x["t"] == "Lists vs tuples"))
    ev = KeywordEvaluator()
    good = ev.evaluate(q, "A list is mutable so you can modify it after creation, while a tuple is immutable and "
                          "cannot be changed. Lists use square brackets and tuples use parentheses. Tuples are "
                          "hashable so they can be dictionary keys and are slightly faster and use less memory.")
    weak = ev.evaluate(q, "A list and a tuple store items.")
    off = ev.evaluate(q, "I like pizza and cricket a lot, it is a very fun game to play on weekends.")
    empty = ev.evaluate(q, "ok")
    assert good.score >= 70 and good.verdict == "Correct"
    assert good.score > weak.score > off.score
    assert off.score <= 10 and empty.score <= 10
    assert "immutable" in " ".join(good.matched_concepts)
    assert weak.missing_concepts and set(good.breakdown) == {"relevance", "keywords", "correctness", "completeness", "clarity"}


def test_symbol_and_stem_keywords():
    q = QuestionSpec("x", ["&&", "optimi", "o(n log n)|n log n"], "hard")
    r = KeywordEvaluator().evaluate(q, "It uses && references and the compiler may optimise; sorting is O(n log n).")
    assert len(r.matched_concepts) == 3


def test_report_classification_and_content():
    assert [classify(s) for s in (90, 70, 50, 20)] == ["Excellent", "Good", "Average", "Needs Improvement"]
    bd = {"relevance": 80, "keywords": 70, "correctness": 70, "completeness": 60, "clarity": 80}
    items = [{"topic": "A", "score": 90, "breakdown": bd, "missing_concepts": [], "verdict": "Correct"},
             {"topic": "B", "score": 20, "breakdown": bd, "missing_concepts": ["gil", "bytecode"], "verdict": "Incorrect"}]
    rep = build_report("Python", "easy", items)
    assert rep["overall_score"] == 55 and rep["classification"] == "Average"
    assert any("A" in s for s in rep["strengths"]) and any("B" in w for w in rep["weaknesses"])
    assert rep["missing_concepts"][0]["concept"] == "gil"
    assert rep["recommended_topics"] == ["Python: B"]
