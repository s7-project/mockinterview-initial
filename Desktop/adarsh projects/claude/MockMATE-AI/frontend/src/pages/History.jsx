import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import api, { errorMessage } from "../api";
import Spinner from "../components/Spinner";

export const fmtDate = (iso) =>
  new Date(iso).toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });

export function InterviewRow({ iv }) {
  const done = iv.status === "completed";
  return (
    <div className="card row between interview-row">
      <div>
        <strong>{iv.category}</strong>
        <span className={`tag tag-${iv.difficulty}`}>{iv.difficulty}</span>
        <div className="muted small">{fmtDate(iv.created_at)}{!done && ` · in progress (${iv.answered}/${iv.total_questions})`}</div>
      </div>
      <div className="row">
        {done && <><span className="badge">{iv.classification}</span><strong className="score-num">{iv.overall_score}<small>/100</small></strong></>}
        <Link className="btn btn-light btn-sm" to={done ? `/results/${iv.id}` : `/interview/${iv.id}`}>{done ? "View report" : "Resume"}</Link>
      </div>
    </div>
  );
}

export default function History() {
  const [items, setItems] = useState(null);
  const [error, setError] = useState("");
  useEffect(() => { api.get("/interviews").then((r) => setItems(r.data)).catch((e) => setError(errorMessage(e))); }, []);

  if (error) return <main className="container section"><p className="alert alert-error">{error}</p></main>;
  if (!items) return <Spinner />;
  return (
    <main className="container section">
      <div className="row between section-head">
        <h1>Interview history</h1>
        <Link to="/interview/new" className="btn btn-primary">New Interview</Link>
      </div>
      {items.length === 0 ? (
        <div className="card empty"><p>Your completed interviews will appear here.</p><Link to="/interview/new" className="btn btn-primary">Start an interview</Link></div>
      ) : (
        <div className="list">{items.map((iv) => <InterviewRow key={iv.id} iv={iv} />)}</div>
      )}
    </main>
  );
}
