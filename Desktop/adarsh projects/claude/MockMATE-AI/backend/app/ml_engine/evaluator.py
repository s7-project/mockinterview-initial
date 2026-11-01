"""Answer evaluation for MockMATE.

The evaluator is modular: ``BaseEvaluator`` defines the contract and
``KeywordEvaluator`` is the current, honest implementation. It estimates quality
from concept coverage, length and structure - it does NOT understand meaning, so a
fluent but wrong answer that uses the right terms can score too high. To plug in an
LLM judge later, subclass ``BaseEvaluator``, register it in ``EVALUATORS`` and set
``EVALUATOR=<name>`` in the environment.
"""
from __future__ import annotations

import math
import os
import re
from abc import ABC, abstractmethod
from dataclasses import dataclass, field, asdict

EXPECTED_WORDS = {"easy": 30, "medium": 45, "hard": 60}
WEIGHTS = {"relevance": 0.15, "keywords": 0.25, "correctness": 0.30, "completeness": 0.15, "clarity": 0.15}
STOPWORDS = set(
    "a an the is are was were be been of in on at to for and or but with by from as it its this that "
    "what how why when which does do did explain difference between about can you your".split()
)


@dataclass
class QuestionSpec:
    text: str
    concepts: list[str]  # each concept is "alt1|alt2|alt3"
    difficulty: str = "medium"
    topic: str = ""


@dataclass
class EvaluationResult:
    score: int
    verdict: str
    breakdown: dict
    matched_concepts: list[str] = field(default_factory=list)
    missing_concepts: list[str] = field(default_factory=list)
    feedback: str = ""
    evaluator: str = "keyword"

    def to_dict(self) -> dict:
        return asdict(self)


class BaseEvaluator(ABC):
    name = "base"

    @abstractmethod
    def evaluate(self, question: QuestionSpec, answer: str) -> EvaluationResult: ...


def _norm(text: str) -> str:
    return re.sub(r"\s+", " ", re.sub(r"[-_]", " ", text.lower())).strip()


def _concept_matches(concept: str, text: str) -> bool:
    for alt in concept.split("|"):
        alt = _norm(alt)
        if not alt:
            continue
        if re.search(r"[a-z0-9]", alt) is None:  # pure symbol such as "&&", "~", "*"
            if alt in text:
                return True
            continue
        pattern = r"(?<![a-z0-9])" + re.escape(alt)
        if len(alt) <= 3 and alt.isalnum():  # short tokens need a right boundary too
            pattern += r"(?![a-z0-9])"
        if re.search(pattern, text):
            return True
    return False


def _label(concept: str) -> str:
    return concept.split("|")[0].strip()


def _sentences(text: str) -> list[str]:
    return [s for s in re.split(r"[.!?\n]+", text) if s.strip()]


class KeywordEvaluator(BaseEvaluator):
    name = "keyword"

    def evaluate(self, question: QuestionSpec, answer: str) -> EvaluationResult:
        text = _norm(answer)
        words = re.findall(r"[a-z0-9']+", text)
        total = max(len(question.concepts), 1)
        matched = [c for c in question.concepts if _concept_matches(c, text)]
        missing = [c for c in question.concepts if c not in matched]
        n_match = len(matched)

        target = max(3, math.ceil(0.6 * total))
        subject = {w for w in re.findall(r"[a-z0-9]+", _norm(question.text)) if w not in STOPWORDS and len(w) > 2}
        overlap = len(subject & set(words)) > 0

        relevance = min(1.0, 0.8 * min(1.0, n_match / 2) + (0.2 if overlap else 0.0))
        keywords = n_match / total
        correctness = min(1.0, n_match / target)
        expected = EXPECTED_WORDS.get(question.difficulty, 45)
        completeness = 0.4 * min(1.0, len(words) / expected) + 0.6 * keywords
        clarity = self._clarity(answer, words)

        dims = dict(relevance=relevance, keywords=keywords, correctness=correctness,
                    completeness=completeness, clarity=clarity)
        score = round(100 * sum(WEIGHTS[k] * v for k, v in dims.items()))
        if n_match == 0 or len(words) < 3:
            score = min(score, 10)  # off-topic or empty-ish answers cannot score well
        score = max(0, min(100, score))

        verdict = "Correct" if score >= 70 else "Partially correct" if score >= 40 else "Incorrect"
        breakdown = {k: round(v * 100) for k, v in dims.items()}
        return EvaluationResult(
            score=score, verdict=verdict, breakdown=breakdown,
            matched_concepts=[_label(c) for c in matched],
            missing_concepts=[_label(c) for c in missing],
            feedback=self._feedback(verdict, matched, missing, len(words), expected, clarity),
            evaluator=self.name,
        )

    @staticmethod
    def _clarity(answer: str, words: list[str]) -> float:
        if not words:
            return 0.0
        sents = _sentences(answer)
        avg = len(words) / max(len(sents), 1)
        length_ok = min(1.0, len(words) / 20)
        structure = 1.0 if 5 <= avg <= 30 else 0.5
        diversity = min(1.0, len(set(words)) / max(len(words), 1) / 0.6)
        return 0.5 * length_ok + 0.3 * structure + 0.2 * diversity

    @staticmethod
    def _feedback(verdict, matched, missing, n_words, expected, clarity) -> str:
        parts = []
        if matched:
            parts.append("You covered: " + ", ".join(_label(c) for c in matched[:5]) + ".")
        else:
            parts.append("Your answer did not touch the key ideas this question is looking for.")
        if missing and verdict != "Correct":
            parts.append("Try to also mention: " + ", ".join(_label(c) for c in missing[:4]) + ".")
        if n_words < expected * 0.6:
            parts.append("The answer is quite short - add a definition, how it works and an example.")
        if clarity < 0.6 and n_words >= 3:
            parts.append("Structure your answer in 2-4 clear sentences.")
        return " ".join(parts)


EVALUATORS: dict[str, type[BaseEvaluator]] = {"keyword": KeywordEvaluator}


def get_evaluator() -> BaseEvaluator:
    name = os.environ.get("EVALUATOR", "keyword").lower()
    return EVALUATORS.get(name, KeywordEvaluator)()
