import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import api, { errorMessage } from "../api";
import ScoreRing from "../components/ScoreRing";
import Spinner from "../components/Spinner";
import { fmtDate } from "./History";

const DIM_LABEL = { relevance: "Relevance", keywords: "Keyword coverage", correctness: "Concept correctness", completeness: "Completeness", clarity: "Clarity" };
const verdictClass = (v) => (v === "Correct" ? "ok" : v === "Partially correct" ? "mid" : "bad");

function List({ title, items, tone }) {
  return (
    <div className={`card list-card ${tone}`}>
      <h3>{title}</h3>
      <ul>{items.map((s, i) => <li key={i}>{s}</li>)}</ul>
    </div>
  );
}

export default function Results() {
  const { id } = useParams();
  const navigate = useNavigate();
  const [data, setData] = useState(null);
  const [error, setError] = useState("");
  const [openQ, setOpenQ] = useState(null);

  useEffect(() => {
    api.get(`/interviews/${id}/report`).then((r) => setData(r.data)).catch((e) => {
      if (e.response?.status === 409) navigate(`/interview/${id}`, { replace: true });
      else setError(errorMessage(e, "Could not load the report."));
    });
  }, [id, navigate]);

  if (error) return <main className="container section"><p className="alert alert-error">{error}</p></main>;
  if (!data) return <Spinner label="Loading your report..." />;
  const r = data.report;

  return (
    <main className="container section">
      <div className="card result-head">
        <ScoreRing score={r.overall_score} />
        <div>
          <span className={`badge badge-lg cls-${r.classification.replace(/\s/g, "").toLowerCase()}`}>{r.classification}</span>
          <h1>{data.category} interview <span className={`tag tag-${data.difficulty}`}>{data.difficulty}</span></h1>
          <p className="muted">{fmtDate(data.completed_at)}</p>
          <p>{r.personalised_feedback}</p>
        </div>
      </div>

      <div className="grid-2">
        <List title="💪 Strengths" items={r.strengths} tone="good" />
        <List title="⚠ Weaknesses" items={r.weaknesses} tone="warn" />
        <List title="💡 Suggestions for improvement" items={r.suggestions} tone="" />
        <List title="📚 Recommended topics to study" items={r.recommended_topics} tone="" />
      </div>

      {r.missing_concepts.length > 0 && (
        <div className="card">
          <h3>Missing technical concepts</h3>
          <div className="chips">{r.missing_concepts.map((m) => <span key={m.concept + m.topic} className="chip" title={m.topic}>{m.concept}</span>)}</div>
        </div>
      )}

      <div className="card">
        <h3>Performance by criteria</h3>
        {Object.entries(r.dimension_averages).map(([k, v]) => (
          <div className="dim" key={k}><span>{DIM_LABEL[k] || k}</span><div className="bar"><div style={{ width: `${v}%` }} /></div><b>{v}</b></div>
        ))}
      </div>

      <h2>Question by question</h2>
      {data.questions.map((q) => {
        const open = openQ === q.id;
        return (
          <article className="card qa" key={q.id}>
            <button className="qa-head" onClick={() => setOpenQ(open ? null : q.id)} aria-expanded={open}>
              <span><b>Q{q.order}.</b> {q.question}</span>
              <span className="row">
                <span className={`verdict ${verdictClass(q.evaluation.verdict)}`}>{q.evaluation.verdict}</span>
                <b>{q.score}/100</b>
              </span>
            </button>
            {open && (
              <div className="qa-body">
                <p className="small muted">Your answer {q.answer_mode === "audio" && "(transcribed from audio)"}</p>
                <blockquote>{q.answer}</blockquote>
                <p>{q.evaluation.feedback}</p>
                {q.evaluation.matched_concepts.length > 0 && <div className="chips"><span className="small muted">Covered:</span>{q.evaluation.matched_concepts.map((c) => <span key={c} className="chip ok">{c}</span>)}</div>}
                {q.evaluation.missing_concepts.length > 0 && <div className="chips"><span className="small muted">Missing:</span>{q.evaluation.missing_concepts.map((c) => <span key={c} className="chip bad">{c}</span>)}</div>}
              </div>
            )}
          </article>
        );
      })}

      <p className="muted small note">Evaluated by the "{r.evaluator}" evaluator: it measures concept coverage, completeness and clarity, but cannot fully verify technical correctness.</p>
      <div className="row center">
        <Link to="/interview/new" className="btn btn-primary">Practise again</Link>
        <Link to="/history" className="btn btn-light">View history</Link>
      </div>
    </main>
  );
}
