"""Builds the final interview report from per-question evaluation results."""
from __future__ import annotations

from statistics import mean


def classify(score: int) -> str:
    if score >= 80:
        return "Excellent"
    if score >= 65:
        return "Good"
    if score >= 45:
        return "Average"
    return "Needs Improvement"


def build_report(category: str, difficulty: str, items: list[dict], evaluator: str = "keyword") -> dict:
    """items: [{topic, score, breakdown, missing_concepts, verdict}]"""
    scores = [i["score"] for i in items]
    overall = round(mean(scores)) if scores else 0
    classification = classify(overall)
    dim_avg = {k: round(mean(i["breakdown"][k] for i in items)) for k in items[0]["breakdown"]} if items else {}

    strengths = [f"Solid understanding of {i['topic']} ({i['score']}/100)" for i in items if i["score"] >= 70]
    weaknesses = [f"{i['topic']} needs work ({i['score']}/100)" for i in items if i["score"] < 45]
    if dim_avg.get("clarity", 0) >= 70:
        strengths.append("Clear and well-structured explanations")
    if dim_avg.get("completeness", 100) < 50:
        weaknesses.append("Answers are often too brief or leave out important points")
    if dim_avg.get("relevance", 100) < 50:
        weaknesses.append("Some answers drifted away from what the question asked")
    if not strengths:
        strengths.append("You attempted every question - consistency is a good base to build on")
    if not weaknesses:
        weaknesses.append("No major weak area detected - push into harder questions next")

    missing, seen = [], set()
    for i in sorted(items, key=lambda x: x["score"]):
        for c in i["missing_concepts"]:
            if c.lower() not in seen:
                seen.add(c.lower())
                missing.append({"concept": c, "topic": i["topic"]})
    missing = missing[:12]

    weak_topics = [i["topic"] for i in sorted(items, key=lambda x: x["score"]) if i["score"] < 70]
    recommended = [f"{category}: {t}" for t in weak_topics] or [f"{category}: try the next difficulty level"]

    suggestions = []
    if dim_avg.get("completeness", 100) < 60:
        suggestions.append("Structure answers as definition -> how it works -> example -> trade-offs.")
    if dim_avg.get("keywords", 100) < 50:
        suggestions.append("Revise the key terms for each topic and use the correct technical vocabulary.")
    if dim_avg.get("clarity", 100) < 60:
        suggestions.append("Practise answering aloud in 3-5 clear sentences.")
    if weak_topics:
        suggestions.append("Revisit: " + ", ".join(weak_topics[:3]) + ", then retry a mock interview.")
    if not suggestions:
        suggestions.append("Try a harder difficulty or a different category to keep growing.")

    best = max(items, key=lambda x: x["score"])["topic"] if items else ""
    personalised = (
        f"You scored {overall}/100 in this {difficulty} {category} interview ({classification}). "
        + (f"Your strongest answer was on {best}. " if items else "")
        + (f"Focus next on {', '.join(weak_topics[:3])}. " if weak_topics else "Keep practising at higher difficulty. ")
        + "Scores come from a keyword-and-structure evaluator, so treat them as a guide to the concepts you covered, not a final judgement."
    )
    return {
        "overall_score": overall, "classification": classification, "dimension_averages": dim_avg,
        "strengths": strengths, "weaknesses": weaknesses, "missing_concepts": missing,
        "suggestions": suggestions, "recommended_topics": recommended,
        "personalised_feedback": personalised, "evaluator": evaluator,
    }
