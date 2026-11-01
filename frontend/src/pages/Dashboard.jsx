import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import api, { errorMessage } from "../api";
import { useAuth } from "../auth";
import Spinner from "../components/Spinner";
import { InterviewRow } from "./History";

export default function Dashboard() {
  const { user } = useAuth();
  const [data, setData] = useState(null);
  const [error, setError] = useState("");

  useEffect(() => {
    Promise.all([api.get("/stats"), api.get("/interviews")])
      .then(([s, h]) => setData({ stats: s.data, history: h.data }))
      .catch((e) => setError(errorMessage(e)));
  }, []);

  if (error) return <main className="container section"><p className="alert alert-error">{error}</p></main>;
  if (!data) return <Spinner />;
  const { stats, history } = data;
  const resume = history.find((h) => h.status === "in_progress");

  return (
    <main className="container section">
      <div className="dash-head">
        <div>
          <h1>Welcome, {user.full_name.split(" ")[0]} 👋</h1>
          <p className="muted">Ready for another round of practice?</p>
        </div>
        <Link to="/interview/new" className="btn btn-primary btn-lg">Start New Interview</Link>
      </div>

      {resume && (
        <div className="alert alert-info row between">
          <span>You have an unfinished {resume.category} interview ({resume.answered}/{resume.total_questions} answered).</span>
          <Link to={`/interview/${resume.id}`} className="btn btn-light btn-sm">Resume</Link>
        </div>
      )}

      <div className="grid-3 stats">
        <div className="card stat"><span className="muted">Interviews completed</span><strong>{stats.completed}</strong></div>
        <div className="card stat"><span className="muted">Average score</span><strong>{stats.average_score ?? "–"}{stats.average_score != null && <small>/100</small>}</strong></div>
        <div className="card stat"><span className="muted">Best score</span><strong>{stats.best_score ?? "–"}{stats.best_score != null && <small>/100</small>}</strong></div>
      </div>

      <div className="row between section-head">
        <h2>Recent interviews</h2>
        {history.length > 0 && <Link to="/history">View all →</Link>}
      </div>
      {history.length === 0 ? (
        <div className="card empty"><p>No interviews yet.</p><Link to="/interview/new" className="btn btn-primary">Start your first interview</Link></div>
      ) : (
        <div className="list">{history.slice(0, 5).map((iv) => <InterviewRow key={iv.id} iv={iv} />)}</div>
      )}
    </main>
  );
}
