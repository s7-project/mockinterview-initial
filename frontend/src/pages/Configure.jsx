import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import api, { errorMessage } from "../api";
import Spinner from "../components/Spinner";

const DESC = { easy: "Fundamentals and definitions", medium: "Concepts and trade-offs", hard: "Internals and design depth" };

export default function Configure() {
  const navigate = useNavigate();
  const [meta, setMeta] = useState(null);
  const [category, setCategory] = useState("");
  const [difficulty, setDifficulty] = useState("easy");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => { api.get("/meta").then((r) => setMeta(r.data)).catch((e) => setError(errorMessage(e))); }, []);

  async function start() {
    if (busy) return;
    if (!category) return setError("Choose an interview category first.");
    setBusy(true);
    setError("");
    try {
      const { data } = await api.post("/interviews", { category, difficulty });
      navigate(`/interview/${data.id}`);
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  }

  if (!meta) return error ? <main className="container section"><p className="alert alert-error">{error}</p></main> : <Spinner />;
  return (
    <main className="container section narrow">
      <h1>Set up your interview</h1>
      <p className="muted">You will be asked {meta.questions_per_interview} questions, one at a time.</p>
      {error && <p className="alert alert-error" role="alert">{error}</p>}

      <h3>1. Category</h3>
      <div className="choice-grid" role="radiogroup" aria-label="Category">
        {meta.categories.map((c) => (
          <button key={c} type="button" role="radio" aria-checked={category === c}
            className={`choice ${category === c ? "selected" : ""}`} onClick={() => setCategory(c)}>{c}</button>
        ))}
      </div>

      <h3>2. Difficulty</h3>
      <div className="choice-grid three" role="radiogroup" aria-label="Difficulty">
        {meta.difficulties.map((d) => (
          <button key={d} type="button" role="radio" aria-checked={difficulty === d}
            className={`choice ${difficulty === d ? "selected" : ""}`} onClick={() => setDifficulty(d)}>
            <strong className="cap">{d}</strong><span className="muted small">{DESC[d]}</span>
          </button>
        ))}
      </div>

      <button className="btn btn-primary btn-lg btn-block" onClick={start} disabled={busy}>{busy ? "Preparing questions..." : "Start Interview"}</button>
    </main>
  );
}
